// Package seed inserts a realistic explainers demo dataset (Danish gymnasium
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

// Run seeds the explainers demo course (+ assets) for a tenant. Re-running is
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

func (s *seeder) run() error {
	// --- Assets (image + downloadable PDF) so image/download blocks resolve ---
	w, h := 1200, 800
	imgID, err := s.asset(media.Asset{
		Kind: "image", StorageKey: "explainers/molekyle-diagram.png",
		Filename: "molekyle-diagram.png", Mime: "image/png", SizeBytes: 148_000,
		Width: &w, Height: &h,
	})
	if err != nil {
		return err
	}
	pdfID, err := s.asset(media.Asset{
		Kind: "file", StorageKey: "explainers/opgaver-alkaner.pdf",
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
				"alt":   i18n("Diagram over et methan-molekyle"),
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
	if _, err := s.doc("page", "velkommen", "Velkommen til Explainers", map[string]any{
		"body": []any{
			block("hero", map[string]any{
				"heading":    i18n("Forstå organisk kemi — trin for trin"),
				"subheading": i18n("Video-baseret gymnasieforberedelse på dansk."),
				"ctaLabel":   i18n("Start forløbet"),
				"ctaHref":    "/kurser/introduktion-til-organisk-kemi",
			}),
			block("rich_text", map[string]any{
				"value": i18n("Explainers gør svære kemi-emner konkrete med korte videoer, quizzer og opgaver."),
			}),
		},
		"seoTitle":       i18n("Explainers — organisk kemi for gymnasiet"),
		"seoDescription": i18n("Lær organisk kemi med video, quiz og opgaver."),
	}); err != nil {
		return err
	}

	// --- Blog posts (30blackbirds Journal — first real `post`-consumer) ---
	if err := s.seedBlog(); err != nil {
		return err
	}

	return nil
}

// seedBlog inserts the 30blackbirds Journal demo posts (post doc-type) so the blog
// front-end (@30blackbirds/blog) renders real content. Marketing/content blocks;
// rich_text uses format:html for headings/quotes/lists.
func (s *seeder) seedBlog() error {
	posts := []struct {
		slug, title, author, category, excerpt string
		body                                   []any
	}{
		{
			slug: "derfor-byggede-vi-vores-eget-cms", title: "Hvorfor vi byggede vores eget CMS i stedet for at bruge Sanity",
			author: "Allan Asp Christensen", category: "Produkt",
			excerpt: "Resotone startede som en intern nødvendighed og blev til et produkt. Her er de beslutninger der formede det — og hvad vi lærte om at eje sin egen content-pipeline.",
			body: []any{
				block("rich_text", map[string]any{"format": "html", "value": i18n(
					"<p>Vi startede med Sanity, som de fleste. Det er godt værktøj. Men jo mere 30blackbirds voksede, jo tydeligere blev det at vores indhold — kurser, blog, marketing — var kernen i produktet, ikke en detalje vi ville leje plads til hos en tredjepart.</p>" +
						"<h2>Anti-lock-in er ikke gratis, men det er billigere end alternativet</h2>" +
						"<p>Selfhost-først er en af vores grunddoktriner. Det handler ikke om at spare et abonnement — det handler om at <strong>eje sin egen skæbne</strong>: data-residens i EU, ingen pludselige pris-ændringer, og friheden til at forme content-modellen præcis som vores domæne kræver.</p>" +
						"<blockquote><p>Et CMS er ikke et sted man gemmer tekst. Det er den kontrakt mellem dem der skriver og dem der læser.</p><cite>— fra vores interne arkitektur-noter</cite></blockquote>",
				)}),
				block("callout", map[string]any{"variant": "tip", "value": i18n("I Resotone har hvert projekt sine egne komponenter. De gemmes i databasen, redigeres i Studio og kan læses af jeres sites på /delivery/v1/schema.")}),
				block("code", map[string]any{"language": "json", "filename": "GET /api/v1/components", "value": "{\n  \"name\": \"post\",\n  \"kind\": \"content_type\",\n  \"fields\": [\n    { \"name\": \"excerpt\", \"type\": \"text\", \"i18n\": true },\n    { \"name\": \"body\", \"type\": \"blocks\", \"allow\": [\"rich_text\", \"image\", \"callout\", \"code\", \"cta\", \"columns\"] },\n    { \"name\": \"author\", \"type\": \"string\" },\n    { \"name\": \"category\", \"type\": \"string\" }\n  ]\n}"}),
				block("columns", map[string]any{"columns": []any{
					map[string]any{"content": []any{block("rich_text", map[string]any{"format": "html", "value": i18n("<p><strong>Hvad vi vandt:</strong> fuld kontrol over leverings-formatet, multi-tenant fra dag ét, og et delivery-API der passer præcis til vores Nuxt-sites.</p>")})}},
					map[string]any{"content": []any{block("rich_text", map[string]any{"format": "html", "value": i18n("<p><strong>Hvad det kostede:</strong> vi skulle selv bygge editoren, media-pipelinen og RLS-isolationen. Det tog tid — men nu er det vores.</p>")})}},
				}}),
				block("cta", map[string]any{"heading": i18n("Vil du følge med i hvordan Resotone bliver til?"), "label": i18n("Læs flere indlæg"), "href": "/"}),
			},
		},
		{
			slug: "30blackbirds-studio-hvor-musikken-bliver-til", title: "30blackbirds Studio: hvor musikken bliver til",
			author: "Lars Christensen", category: "Håndværk",
			excerpt: "Et kig ind i maskinrummet — hvordan vi tænker værktøj, akustik og arbejdsflow for musikere der vil eje deres eget lyd.",
			body: []any{
				block("rich_text", map[string]any{"format": "html", "value": i18n(
					"<p>Et studie er ikke bare et rum med mikrofoner. Det er en holdning til hvordan musik bliver til — og hvem den tilhører bagefter.</p>" +
						"<h2>Værktøj der kommer musikeren i møde</h2>" +
						"<p>Vi bygger vores værktøjer efter ét princip: de skal føles som at spille, ikke som at klikke gennem menuer.</p>",
				)}),
				block("callout", map[string]any{"variant": "info", "value": i18n("Alt hvad vi bygger til studiet, bygger vi også til os selv først. Hvis det ikke holder i vores egen hverdag, sender vi det ikke videre.")}),
				block("rich_text", map[string]any{"format": "html", "value": i18n("<p>Fra optagelse til udgivelse holder vi kæden kort og gennemsigtig. Ingen sorte bokse, ingen data der forsvinder ind i en platform vi ikke styrer.</p>")}),
			},
		},
		{
			slug: "musikeren-er-kunden-ikke-produktet", title: "Musikeren er kunden — ikke produktet",
			author: "Allan Asp Christensen", category: "Etik",
			excerpt: "Vores holdning til AI-scraping, streaming-økonomi og hvem der bør betale. En etik-note fra folkene bag 30blackbirds Backstage.",
			body: []any{
				block("rich_text", map[string]any{"format": "html", "value": i18n(
					"<p>Der er en grundlæggende forskel på at bygge <em>for</em> musikere og at bygge <em>af</em> musikere. Vi insisterer på det sidste.</p>" +
						"<blockquote><p>Når produktet er gratis, er du produktet. Vi vil hellere have en kunde end en bruger vi kan sælge videre.</p><cite>— 30blackbirds-manifestet</cite></blockquote>",
				)}),
				block("callout", map[string]any{"variant": "warn", "value": i18n("Vi træner ikke modeller på musik uden samtykke, og vi sælger ikke lytterdata. Det er ikke en feature — det er en grænse.")}),
				block("rich_text", map[string]any{"format": "html", "value": i18n("<p>Pladeselskabet betaler. Musikeren ejer. Lytteren respekteres. Det er ikke kompliceret — det kræver bare at man mener det.</p>")}),
				block("cta", map[string]any{"heading": i18n("Enig? Uenig?"), "label": i18n("Skriv til os"), "href": "mailto:hej@30blackbirds.dk"}),
			},
		},
	}
	for _, p := range posts {
		if _, err := s.doc("post", p.slug, p.title, map[string]any{
			"excerpt": i18n(p.excerpt), "author": p.author, "category": p.category, "body": p.body,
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

// doc validates a body against its schema, sanitizes it as a save through the
// editor API would, creates + publishes it, and returns its id.
func (s *seeder) doc(typ, slug, title string, body map[string]any) (uuid.UUID, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return uuid.Nil, err
	}
	if err := schema.ValidateDocument(s.reg, typ, raw); err != nil {
		return uuid.Nil, fmt.Errorf("seed %s/%s invalid: %w", typ, slug, err)
	}
	raw, err = schema.SanitizeDocument(s.reg, typ, raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed sanitize %s/%s: %w", typ, slug, err)
	}
	d, err := s.store.Create(s.ctx, s.tenant, content.CreateInput{Type: typ, Slug: slug, Title: title, Body: raw})
	if errors.Is(err, content.ErrSlugConflict) {
		// Idempotent re-seed: a slug that already exists (e.g. re-running seed to
		// add blog posts to the already-seeded explainers tenant) reuses the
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
