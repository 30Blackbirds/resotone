package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// pageStateTx reads what decides whether d may be published. types are the
// types it has or gets: only when every one of them is a global component is it
// not a page. The caller holds the document's lock.
func pageStateTx(ctx context.Context, tx pgx.Tx, d Document, types ...string) (pageState, error) {
	if len(types) == 0 {
		types = []string{d.Type}
	}
	var p pageState
	var r Review
	var state *string
	var sentBy, message *string
	var sentAt *time.Time
	var revision *int
	err := tx.QueryRow(ctx, `
		select d.revision, coalesce(d.changed_at, d.updated_at),
		       coalesce(d.changed_by, (select v.editor from resonans_app.document_versions v
		         where v.tenant_id = d.tenant_id and v.document_id = d.id order by v.version desc limit 1), ''),
		       coalesce((select s.approval_required from resonans_app.tenant_settings s where s.tenant_id = d.tenant_id), false)
		         and exists (select 1 from unnest($2::text[]) t(name) where not exists (
		           select 1 from resonans_app.components c
		           where c.tenant_id = d.tenant_id and c.name = t.name and c.kind = 'global')),
		       r.state, r.sent_by, r.sent_at, r.asked, r.message, r.revision, r.answered_by, r.answered_at, r.comment_id
		from resonans_app.documents d
		left join resonans_app.document_reviews r on r.tenant_id = d.tenant_id and r.document_id = d.id
		where d.id = $1`, d.ID, types).
		Scan(&p.revision, &p.changedAt, &p.changedBy, &p.required,
			&state, &sentBy, &sentAt, &r.Asked, &message, &revision, &r.AnsweredBy, &r.AnsweredAt, &r.CommentID)
	if err != nil {
		return pageState{}, fmt.Errorf("content: read review: %w", err)
	}
	if state != nil {
		r.State, r.SentBy, r.SentAt, r.Message = *state, *sentBy, *sentAt, *message
		if revision != nil {
			r.revision = *revision
		}
		p.review = &r
	}
	return p, nil
}

// checkApproved is ErrApprovalRequired when the project's rule holds the page
// back (US-R166). Everything that publishes a page asks it, in the transaction
// that publishes.
func checkApproved(ctx context.Context, tx pgx.Tx, d Document) error {
	p, err := pageStateTx(ctx, tx, d)
	if err == nil && p.refuses() {
		err = ErrApprovalRequired
	}
	return err
}

// SendForReview implements Reviews.
func (s *PostgresStore) SendForReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewRequest) (EditorDocument, error) {
	return s.reviewOp(ctx, tenantID, id, func(tx pgx.Tx, st editState) error {
		if err := checkBase(ctx, tx, st, in.BaseVersion); err != nil {
			return err
		}
		if !st.pending() {
			return ErrNothingToReview
		}
		if _, err := tx.Exec(ctx, `
			insert into resonans_app.document_reviews (tenant_id, document_id, state, sent_by, asked, message)
			values ($1, $2, 'in_review', $3, $4, $5)
			on conflict (tenant_id, document_id) do update set
			  state = excluded.state, sent_by = excluded.sent_by, sent_at = now(), asked = excluded.asked,
			  message = excluded.message, revision = null, answered_by = null, answered_at = null, comment_id = null`,
			tenantID, id, in.By, in.Asked, in.Message); err != nil {
			return err
		}
		return record(ctx, tx, st.edited(), activity.ReviewSent)
	})
}

// AnswerReview implements Reviews.
func (s *PostgresStore) AnswerReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewAnswer) (EditorDocument, error) {
	return s.reviewOp(ctx, tenantID, id, func(tx pgx.Tx, st editState) error {
		p, err := pageStateTx(ctx, tx, st.doc)
		if err != nil {
			return err
		}
		r, err := p.answer(in, time.Now())
		if err != nil {
			return err
		}
		if in.Comment != nil {
			comment, err := in.Comment(ctx, tx)
			if err != nil {
				return err
			}
			r.CommentID = &comment
		}
		if _, err := tx.Exec(ctx, `
			update resonans_app.document_reviews set
			  state = $2, revision = $3, answered_by = $4, answered_at = now(), comment_id = $5
			where document_id = $1`, id, r.State, r.revision, r.AnsweredBy, r.CommentID); err != nil {
			return err
		}
		return record(ctx, tx, st.edited(), in.answers())
	})
}

// reviewOp runs one step on a document outside the bin, under its lock, and
// gives the document as it is after.
func (s *PostgresStore) reviewOp(ctx context.Context, tenantID, id uuid.UUID, op func(tx pgx.Tx, st editState) error) (EditorDocument, error) {
	var out EditorDocument
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		st, err := loadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := op(tx, st); err != nil {
			return err
		}
		out, err = s.editorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// OpenReviews implements Reviews.
func (s *PostgresStore) OpenReviews(ctx context.Context, tenantID uuid.UUID) ([]ReviewItem, error) {
	out := []ReviewItem{}
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select document_id, state, sent_by, sent_at, asked
			from resonans_app.document_reviews where state in ('in_review', 'sent_back') order by sent_at, document_id`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (it ReviewItem, err error) {
			err = row.Scan(&it.DocumentID, &it.State, &it.SentBy, &it.SentAt, &it.Asked)
			return it, err
		})
		return err
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		err = fmt.Errorf("content: open reviews: %w", err)
	}
	return out, err
}
