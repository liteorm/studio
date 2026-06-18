package main

import (
	"context"
	"log"
	"math/rand"
	"strings"
	"time"

	liteorm "liteorm.org"
	"liteorm.org/orm"
	"liteorm.org/query"
)

// seed fills an empty database with a realistic spread of rows so the studio has
// something to explore. It is idempotent: if users already exist it returns. The
// writes go straight through liteorm (not the studio handler), so seeding works
// even when the studio itself is compiled read-only (-tags studio_readonly).
func seed(ctx context.Context, db *liteorm.DB) {
	if n, _ := query.Select[User](db).Count(ctx); n > 0 {
		return // already seeded
	}
	now := time.Now()

	users := orm.NewRepo[User](db)
	profiles := orm.NewRepo[Profile](db)
	cats := orm.NewRepo[Category](db)
	posts := orm.NewRepo[Post](db)
	comments := orm.NewRepo[Comment](db)
	tagsRepo := orm.NewRepo[Tag](db)

	// Users — a mix of roles and a couple of deactivated accounts.
	type ud struct {
		name, role, company string
		active              bool
	}
	userSpecs := []ud{
		{"Alice Johnson", "admin", "Hashicorp", true},
		{"Bob Smith", "editor", "Cloudflare", true},
		{"Carol Nguyen", "editor", "Fly.io", true},
		{"David Lee", "member", "Tailscale", true},
		{"Eve Martins", "member", "Render", true},
		{"Frank Castle", "member", "", false},
		{"Grace Hopper", "admin", "Anthropic", true},
		{"Henry Ford", "member", "Vercel", true},
		{"Iris Chen", "editor", "Supabase", true},
		{"Jack Ryan", "member", "", false},
		{"Kara Lang", "member", "Neon", true},
		{"Liam Park", "member", "Turso", true},
	}
	var us []User
	for i, s := range userSpecs {
		u := User{
			Name:      s.name,
			Email:     slugify(s.name) + "@example.com",
			Role:      s.role,
			Active:    s.active,
			Bio:       s.name + " writes about backend systems and databases.",
			CreatedAt: now.AddDate(0, 0, -(len(userSpecs)*3 - i*3)),
		}
		_ = users.Create(ctx, &u)
		us = append(us, u)
		if i%4 != 0 { // most users have a profile
			_ = profiles.Create(ctx, &Profile{
				UserID:  u.ID,
				Avatar:  "https://api.dicebear.com/7.x/identicon/svg?seed=" + slugify(s.name),
				Website: "https://" + slugify(s.name) + ".dev",
				Company: s.company,
				Karma:   rand.Intn(500),
			})
		}
	}

	// Categories.
	catSpecs := [][2]string{
		{"Go", "The Go programming language: idioms, stdlib, tooling."},
		{"Databases", "SQL and storage engines, indexing, query planning."},
		{"AI & LLMs", "Building with large language models and agents."},
		{"DevOps", "CI/CD, containers, observability, and deployment."},
		{"Web", "HTTP, APIs, frontends, and everything in between."},
		{"Architecture", "Patterns, trade-offs, and system design."},
	}
	var cs []Category
	for _, c := range catSpecs {
		cat := Category{Name: c[0], Slug: slugify(c[0]), Description: c[1]}
		_ = cats.Create(ctx, &cat)
		cs = append(cs, cat)
	}

	// Tags.
	tagSpecs := [][2]string{
		{"tutorial", "#00b894"}, {"performance", "#e17055"}, {"sqlite", "#0984e3"},
		{"postgres", "#6c5ce7"}, {"generics", "#fdcb6e"}, {"testing", "#00cec9"},
		{"concurrency", "#d63031"}, {"design", "#a29bfe"}, {"release", "#55efc4"},
		{"opinion", "#fab1a0"},
	}
	var ts []Tag
	for _, t := range tagSpecs {
		tg := Tag{Name: t[0], Color: t[1]}
		_ = tagsRepo.Create(ctx, &tg)
		ts = append(ts, tg)
	}

	// Posts — spread across authors, categories, and time.
	titles := []string{
		"Getting Started with the liteorm Query Builder",
		"Why CGo-Free SQLite Changes Everything",
		"Generics-First Data Access in Go",
		"N+1 Queries and How liteorm Avoids Them",
		"Normalized Errors Across Four Backends",
		"Building a Blog Backend in 100 Lines",
		"FTS5 Full-Text Search, Demystified",
		"Vector Search Without a Separate Database",
		"Soft Deletes Done Right",
		"Reviewable Migrations vs. Auto-Migrate",
		"Typed Columns from a Live Schema",
		"The Two-Front-End ORM Pattern",
		"Streaming Rows with iter.Seq2",
		"Upserts and Bulk Inserts at Scale",
		"Postgres LISTEN/NOTIFY in Practice",
		"Changesets for Audit Logs and Undo",
		"A Studio for Your Database, In-Tree",
		"Natural-Language Filters with an LLM",
		"Charting SQL Results Automatically",
		"From gorm to liteorm: A Migration Diary",
		"Composite Primary Keys, Explained",
		"Has-One, Has-Many, and Polymorphic Relations",
		"Connection Pooling and db.Stats()",
		"Encryption at Rest for SQLite",
		"Window Functions in the Query Builder",
		"CTEs and Recursive Queries",
		"Hybrid Search with Reciprocal Rank Fusion",
		"Type-Safe WHERE Predicates",
		"Embedding a Frontend with go:embed",
		"Testing Data Layers Without a Mock",
		"The Cost of an ORM, Measured",
		"JSONB Operators, Typed",
		"Array Columns and Containment",
		"Indexing Strategies for Read-Heavy Apps",
		"Batching Writes in One Transaction",
		"A Tour of the liteorm Skills",
	}
	bodies := "This post walks through the idea end to end, with runnable examples and the trade-offs that matter in production. We start from the simplest version and add only what the use case needs."
	var ps []Post
	for _, title := range titles {
		author := us[rand.Intn(len(us))]
		cat := cs[rand.Intn(len(cs))]
		created := now.AddDate(0, 0, -rand.Intn(120))
		p := Post{
			Title:      title,
			Slug:       slugify(title),
			Body:       bodies,
			Excerpt:    title + " — a practical walkthrough.",
			Published:  rand.Float32() > 0.25,
			ViewCount:  rand.Intn(8000),
			Rating:     float64(rand.Intn(50)) / 10.0,
			AuthorID:   author.ID,
			CategoryID: cat.ID,
			CreatedAt:  created,
			UpdatedAt:  created.AddDate(0, 0, rand.Intn(10)),
		}
		_ = posts.Create(ctx, &p)
		ps = append(ps, p)

		// Many-to-many: 1–4 tags per post via the join table.
		used := map[int64]bool{}
		for n := rand.Intn(4) + 1; n > 0; n-- {
			tag := ts[rand.Intn(len(ts))]
			if used[tag.ID] {
				continue
			}
			used[tag.ID] = true
			_, _ = db.ExecContext(ctx, "INSERT OR IGNORE INTO post_tags (post_id, tag_id) VALUES (?, ?)", p.ID, tag.ID)
		}
	}

	// Comments — a handful per post, from random users.
	snippets := []string{
		"Great write-up, this clarified a lot for me.",
		"How does this hold up under heavy concurrency?",
		"I've been waiting for exactly this. Thanks!",
		"Minor nit: the second example has an off-by-one.",
		"Could you compare this with the gorm approach?",
		"Bookmarked. Sharing with my team.",
		"The benchmark numbers are impressive.",
		"Does this work the same on Postgres?",
		"Would love a follow-up on the migration path.",
		"This is the cleanest explanation I've seen.",
	}
	for _, p := range ps {
		for n := rand.Intn(5); n > 0; n-- {
			author := us[rand.Intn(len(us))]
			_ = comments.Create(ctx, &Comment{
				Body:      snippets[rand.Intn(len(snippets))],
				PostID:    p.ID,
				AuthorID:  author.ID,
				Approved:  rand.Float32() > 0.3,
				CreatedAt: p.CreatedAt.AddDate(0, 0, rand.Intn(20)+1),
			})
		}
	}

	log.Printf("seeded: %d users, %d categories, %d tags, %d posts", len(us), len(cs), len(ts), len(ps))
}

// slugify lowercases s and collapses every run of non-alphanumeric characters
// into a single dash, trimming dashes from the ends.
func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
