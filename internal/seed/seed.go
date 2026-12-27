// Package seed inserts a realistic demo dataset (a Danish upper secondary
// organic-chemistry course) so consumers can render against real
// Resotone content instead of mocks. Domain data is realistic, not lorem
// (rockfaker doctrine). All documents are validated against the schema before
// insert and published.
package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Run seeds the demo course (+ assets) for a tenant. Re-running is
// safe: existing documents (by slug) and assets (by storage key) are reused.
func Run(ctx context.Context, store content.Store, assets media.Store, reg *schema.Registry, tenantID uuid.UUID) error {
	s := &seeder{ctx: ctx, store: store, assets: assets, reg: reg, tenant: tenantID}
	return s.run()
}

type seeder struct {
	ctx    context.Context
	store  content.Store
	assets media.Store
	reg    *schema.Registry
	tenant uuid.UUID
}

func i18n(da string) map[string]any { return map[string]any{"da": da} }

func daEn(da, en string) map[string]any { return map[string]any{"da": da, "en": en} }

func (s *seeder) run() error {
	// --- Assets (image + downloadable PDF) so image/download blocks resolve ---
	w, h := 1200, 800
	imgID, err := s.asset(media.Asset{
		Kind: "image", StorageKey: "demo/molekyle-diagram.png",
		Filename: "molekyle-diagram.png", Mime: "image/png", SizeBytes: 148_000,
		Width: &w, Height: &h, Alt: "Diagram over et methan-molekyle",
	})
	if err != nil {
		return err
	}
	pdfID, err := s.asset(media.Asset{
		Kind: "file", StorageKey: "demo/opgaver-alkaner.pdf",
		Filename: "opgaver-alkaner.pdf", Mime: "application/pdf", SizeBytes: 92_000,
	})
	if err != nil {
		return err
	}

	// --- Quiz doc (answer key; delivery serves it, the consumer redacts) ---
	quizID, err := s.doc("quiz", "kulstof-bindinger", "Kulstof-bindinger", map[string]any{
		"question": i18n("Hvor mange kovalente bindinger danner et kulstofatom typisk?"),
		"type":     "single",
		"options": []any{
			map[string]any{"id": "a", "label": i18n("4"), "correct": true},
			map[string]any{"id": "b", "label": i18n("2"), "correct": false},
			map[string]any{"id": "c", "label": i18n("6"), "correct": false},
		},
		"explanation": i18n("Kulstof har 4 valenselektroner og danner derfor typisk 4 kovalente bindinger."),
	})
	if err != nil {
		return err
	}

	// --- Lessons (varied blocks) ---
	les1, err := s.doc("lesson", "hvad-er-organisk-kemi", "Hvad er organisk kemi?", map[string]any{
		"summary":          i18n("Introduktion til kulstofkemiens grundbegreber."),
		"estimatedMinutes": 12,
		"body": []any{
			block("rich_text", map[string]any{
				"value":  i18n("Organisk kemi er læren om kulstofforbindelser. Kulstof er unikt, fordi det kan danne lange kæder og ringe."),
				"format": "portable_text",
			}),
			block("video_embed", map[string]any{
				"provider": "vimeo", "videoId": "76979871",
				"title": i18n("Introduktion til organisk kemi"),
			}),
			block("callout", map[string]any{
				"variant": "tip",
				"value":   i18n("Husk: 'organisk' betyder ikke 'levende' — det handler om kulstof."),
			}),
			block("image", map[string]any{
				"asset": imgID.String(),
			}),
		},
	})
	if err != nil {
		return err
	}
	les2, err := s.doc("lesson", "alkaner-og-alkener", "Alkaner og alkener", map[string]any{
		"summary":          i18n("De simpleste kulbrinter og deres bindinger."),
		"estimatedMinutes": 18,
		"body": []any{
			block("rich_text", map[string]any{
				"value": i18n("Alkaner har kun enkeltbindinger; alkener har mindst én dobbeltbinding."),
			}),
			block("code", map[string]any{
				"language": "text", "value": "CH4  (methan)\nC2H6 (ethan)\nC2H4 (ethen)",
				"filename": "molekylformler.txt",
			}),
			block("download", map[string]any{
				"asset": pdfID.String(),
				"label": i18n("Øvelsesopgaver: alkaner (PDF)"),
			}),
			block("quiz", map[string]any{"quizRef": quizID.String()}),
		},
	})
	if err != nil {
		return err
	}
	les3, err := s.doc("lesson", "isomeri", "Isomeri", map[string]any{
		"summary":          i18n("Samme formel, forskellig struktur."),
		"estimatedMinutes": 15,
		"body": []any{
			block("rich_text", map[string]any{
				"value": i18n("Isomerer har samme molekylformel men forskellig strukturformel og dermed forskellige egenskaber."),
			}),
			block("callout", map[string]any{
				"variant": "info",
				"value":   i18n("Butan og isobutan har begge formlen C4H10, men koger ved forskellige temperaturer."),
			}),
		},
	})
	if err != nil {
		return err
	}

	// --- Modules (ref lessons) ---
	mod1, err := s.doc("module", "kulstofforbindelser", "Kulstofforbindelser", map[string]any{
		"description": i18n("Grundlaget: hvad kulstof kan, og hvordan vi navngiver forbindelser."),
		"lessons": []any{
			map[string]any{"lesson": les1.String()},
			map[string]any{"lesson": les2.String()},
		},
	})
	if err != nil {
		return err
	}
	mod2, err := s.doc("module", "struktur-og-isomeri", "Struktur og isomeri", map[string]any{
		"description": i18n("Hvordan strukturen bestemmer stoffets egenskaber."),
		"lessons":     []any{map[string]any{"lesson": les3.String()}},
	})
	if err != nil {
		return err
	}

	// --- Course (ref modules) ---
	if _, err := s.doc("course", "introduktion-til-organisk-kemi", "Introduktion til organisk kemi", map[string]any{
		"description": i18n("Et gymnasieforløb om kulstofkemiens grundbegreber, bindinger og isomeri."),
		"coverImage":  imgID.String(),
		"subject":     "Kemi",
		"modules": []any{
			map[string]any{"module": mod1.String()},
			map[string]any{"module": mod2.String()},
		},
	}); err != nil {
		return err
	}

	// --- Standalone marketing page ---
	if _, err := s.doc("page", "velkommen", "Velkommen til kemikurset", map[string]any{
		"body": []any{
			block("hero", map[string]any{
				"heading":    i18n("Forstå organisk kemi — trin for trin"),
				"subheading": i18n("Video-baseret gymnasieforberedelse på dansk."),
				"ctaLabel":   i18n("Start forløbet"),
				"ctaHref":    "/kurser/introduktion-til-organisk-kemi",
			}),
			block("rich_text", map[string]any{
				"value": i18n("Kurset gør svære kemi-emner konkrete med korte videoer, quizzer og opgaver."),
			}),
		},
		"seoTitle":       i18n("Organisk kemi for gymnasiet"),
		"seoDescription": i18n("Lær organisk kemi med video, quiz og opgaver."),
	}); err != nil {
		return err
	}

	// --- Blog posts ---
	if err := s.seedBlog(); err != nil {
		return err
	}

	return nil
}

// seedBlog inserts three blog posts in Danish and English, so a blog front end renders
// real content. The people, band, album and venue in them are invented: they are taken from
// internal/testfake (rockfaker, seed 42), and addresses are under example.com.
// The texts are written here as HTML, which doc turns into Portable Text.
func (s *seeder) seedBlog() error {
	html := func(da, en string) map[string]any {
		return block("rich_text", map[string]any{"value": daEn(da, en)})
	}
	posts := []struct {
		slug, title, author, category string
		excerpt                       map[string]any
		body                          []any
	}{
		{
			slug: "saadan-er-et-indlaeg-bygget-op", title: "Sådan er et indlæg bygget op",
			author: "Agnes Hedegaard", category: "Guide",
			excerpt: daEn(
				"Et indlæg er en række blokke. Her ser du de mest brugte, og hvordan du ændrer dem.",
				"A post is a list of blocks. Here are the most used ones, and how to change them.",
			),
			body: []any{
				html(
					"<p>Dette indlæg er demoindhold. Ret i det, flyt rundt på blokkene, eller slet det, når du har set, hvordan det virker.</p>"+
						"<h2>En blok har én opgave</h2>"+
						"<p>Tekst, billeder, kode og knapper er hver sin blok. Derfor kan du <strong>flytte en blok</strong> uden at røre resten af siden.</p>"+
						"<blockquote><p>Skriv teksten først. Vælg blokke bagefter.</p></blockquote>",
					"<p>This post is demo content. Edit it, move the blocks around, or delete it once you have seen how it works.</p>"+
						"<h2>A block has one job</h2>"+
						"<p>Text, images, code and buttons are separate blocks. That lets you <strong>move one block</strong> without touching the rest of the page.</p>"+
						"<blockquote><p>Write the text first. Choose blocks afterwards.</p></blockquote>",
				),
				block("callout", map[string]any{"variant": "tip", "value": daEn(
					"Hvert projekt har sine egne komponenter. De redigeres i Studio, og et website kan læse dem på /delivery/v1/schema.",
					"Each project has its own components. They are edited in Studio, and a website can read them at /delivery/v1/schema.",
				)}),
				block("code", map[string]any{"language": "json", "filename": "GET /api/v1/components", "value": "{\n  \"name\": \"post\",\n  \"kind\": \"content_type\",\n  \"fields\": [\n    { \"name\": \"excerpt\", \"type\": \"text\", \"i18n\": true },\n    { \"name\": \"body\", \"type\": \"blocks\", \"allow\": [\"rich_text\", \"image\", \"callout\", \"code\", \"cta\", \"columns\"] },\n    { \"name\": \"author\", \"type\": \"string\" },\n    { \"name\": \"category\", \"type\": \"string\" }\n  ]\n}"}),
				block("columns", map[string]any{"columns": []any{
					map[string]any{"content": []any{html(
						"<p><strong>Kladde:</strong> kun redaktører kan se den. Du kan gemme så tit, du vil.</p>",
						"<p><strong>Draft:</strong> only editors can see it. Save as often as you like.</p>",
					)}},
					map[string]any{"content": []any{html(
						"<p><strong>Udgivet:</strong> websitet viser den. Nye ændringer venter, til du udgiver igen.</p>",
						"<p><strong>Published:</strong> the website shows it. New changes wait until you publish again.</p>",
					)}},
				}}),
				block("cta", map[string]any{
					"heading": daEn("Vil du se flere eksempler?", "Want to see more examples?"),
					"label":   daEn("Læs de andre indlæg", "Read the other posts"), "href": "/",
				}),
			},
		},
		{
			slug: "kobber-natbus-paa-ekko-klub", title: "Kobber Natbus spiller på Ekko Klub",
			author: "Jesper Thomsen", category: "Koncert",
			excerpt: daEn(
				"Bandet fra Malmö spiller albummet Midnat Havn fra start til slut i Aalborg.",
				"The band from Malmö plays the album Midnat Havn from start to finish in Aalborg.",
			),
			body: []any{
				html(
					"<p>Kobber Natbus blev dannet i Malmö i 1993. Nu tager de Midnat Havn fra 2005 med til Ekko Klub i Aalborg.</p>"+
						"<h2>Hele albummet</h2>"+
						"<p>De 12 numre bliver spillet i samme rækkefølge som på pladen. Efter en pause følger ældre sange.</p>",
					"<p>Kobber Natbus formed in Malmö in 1993. Now they bring Midnat Havn from 2005 to Ekko Klub in Aalborg.</p>"+
						"<h2>The whole album</h2>"+
						"<p>The 12 tracks are played in the same order as on the record. Older songs follow after a break.</p>",
				),
				block("callout", map[string]any{"variant": "info", "value": daEn(
					"Der er plads til 270 gæster. Bandet, albummet og stedet er opdigtet.",
					"There is room for 270 guests. The band, the album and the venue are invented.",
				)}),
				html(
					"<p>Tina Larsen synger, og Bjørk Petersen spiller guitar.</p>",
					"<p>Tina Larsen sings, and Bjørk Petersen plays the guitar.</p>",
				),
			},
		},
		{
			slug: "tjek-foer-du-udgiver", title: "Tre ting at tjekke, før du udgiver",
			author: "Agnes Hedegaard", category: "Redaktion",
			excerpt: daEn(
				"Læs teksten højt, prøv dine links, og beskriv dine billeder.",
				"Read the text aloud, try your links and describe your images.",
			),
			body: []any{
				html(
					"<p>Læs teksten <em>højt</em>. Det, du snubler over, snubler læseren også over. Prøv derefter hvert link.</p>"+
						"<blockquote><p>Beskriv billedet, som om du fortalte om det i telefonen.</p></blockquote>",
					"<p>Read the text <em>aloud</em>. Where you stumble, the reader will too. Then try every link.</p>"+
						"<blockquote><p>Describe the image as if you were on the phone.</p></blockquote>",
				),
				block("callout", map[string]any{"variant": "warn", "value": daEn(
					"Når du udgiver, får dit website den nye version.",
					"When you publish, your website gets the new version.",
				)}),
				html(
					"<p>Fandt du en fejl bagefter? Ret den, og udgiv igen. Den tidligere version ligger i historikken.</p>",
					"<p>Found a mistake afterwards? Correct it and publish again. The earlier version is in the history.</p>",
				),
				block("cta", map[string]any{
					"heading": daEn("Mangler der noget på listen?", "Is something missing from the list?"),
					"label":   daEn("Skriv til redaktionen", "Write to the editors"), "href": "mailto:redaktion@example.com",
				}),
			},
		},
	}
	for _, p := range posts {
		if _, err := s.doc("post", p.slug, p.title, map[string]any{
			"excerpt": p.excerpt, "author": p.author, "category": p.category, "body": p.body,
		}); err != nil {
			return err
		}
	}
	return nil
}

// asset returns the id of the tenant's live asset with this storage key, or
// creates one. Assets have no unique field, so without the lookup every re-run
// would add a row that no document points at: the re-run reuses the documents
// of the first run, and those reference the first run's assets. When earlier
// runs left duplicates, the oldest is the one those documents reference.
func (s *seeder) asset(a media.Asset) (uuid.UUID, error) {
	page, err := s.assets.List(s.ctx, s.tenant, media.ListFilter{})
	live := page.Assets
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed list assets: %w", err)
	}
	var found *media.Asset
	for i := range live {
		c := &live[i]
		if c.StorageKey != a.StorageKey {
			continue
		}
		if found == nil || c.CreatedAt.Before(found.CreatedAt) ||
			(c.CreatedAt.Equal(found.CreatedAt) && c.ID.String() < found.ID.String()) {
			found = c
		}
	}
	if found != nil {
		return found.ID, nil
	}
	created, err := s.assets.Create(s.ctx, s.tenant, a)
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed asset %s: %w", a.Filename, err)
	}
	return created.ID, nil
}

// doc turns the texts of a body into Portable Text, checks and normalizes it as
// a save through the editor API would, creates + publishes it, and returns its
// id.
func (s *seeder) doc(typ, slug, title string, body map[string]any) (uuid.UUID, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return uuid.Nil, err
	}
	read, err := s.reg.ReadRichText(typ, raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed %s/%s: %w", typ, slug, err)
	}
	raw = read.Body
	if err := schema.ValidateDocument(s.reg, typ, raw); err != nil {
		return uuid.Nil, fmt.Errorf("seed %s/%s invalid: %w", typ, slug, err)
	}
	raw, err = schema.NormalizeDocument(s.reg, typ, raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed normalize %s/%s: %w", typ, slug, err)
	}
	d, err := s.store.Create(s.ctx, s.tenant, content.CreateInput{Type: typ, Slug: slug, Title: title, Body: raw})
	if errors.Is(err, content.ErrSlugConflict) {
		// Idempotent re-seed: a slug that already exists (e.g. re-running seed to
		// add blog posts to a tenant seeded before) reuses the
		// existing doc instead of failing the whole run.
		existing, gerr := s.store.GetBySlug(s.ctx, s.tenant, typ, slug)
		if gerr != nil {
			return uuid.Nil, fmt.Errorf("seed lookup existing %s/%s: %w", typ, slug, gerr)
		}
		return existing.ID, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed create %s/%s: %w", typ, slug, err)
	}
	if _, err := s.store.Publish(s.ctx, s.tenant, d.ID); err != nil {
		return uuid.Nil, fmt.Errorf("seed publish %s/%s: %w", typ, slug, err)
	}
	return d.ID, nil
}

// block builds a content block with its _type.
func block(t string, fields map[string]any) map[string]any {
	m := map[string]any{"_type": t}
	for k, v := range fields {
		m[k] = v
	}
	return m
}
