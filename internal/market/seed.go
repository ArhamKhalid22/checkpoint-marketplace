package market

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed schema.sql
var schema string

type demoProduct struct {
	slug, title, platform, genre, description string
	retail, popularity, price                 int
}

var demoProducts = []demoProduct{
	{"neon-divide", "Neon Divide", "Steam", "Action RPG", "Take the night shift in a rain-soaked megacity. Run contraband through the lower districts, build alliances and decide which side of the Divide gets to see tomorrow.", 4999, 100, 1774},
	{"ashfall-protocol", "Ashfall Protocol", "Steam", "Survival", "Lead a stranded survey crew across an active volcanic shelf. Every expedition forces a choice between the resources you need and the people you came to save.", 3999, 94, 1224},
	{"hollow-circuit", "Hollow Circuit", "Xbox", "Puzzle", "Bring a deserted orbital station back online one impossible circuit at a time. Rewire the rooms themselves to reveal what happened to the last crew.", 2999, 91, 799},
	{"iron-reverie", "Iron Reverie", "PlayStation", "Strategy", "Command a battered convoy of walking machines across a flooded continent. Plan each encounter around terrain, sight lines and the pilots you can afford to risk.", 5499, 88, 2414},
	{"verdant-ghost", "Verdant Ghost", "Steam", "Adventure", "Follow a botanical signal into a city the jungle swallowed. Decode what its living ruins remember as the route changes around you.", 2499, 83, 824},
	{"blackwater-drift", "Blackwater Drift", "Xbox", "Racing", "Race on abandoned coastal roads in the hours before dawn. Tune your car for changing weather and learn when a risky line is worth taking.", 3999, 78, 1524},
	{"solstice-keep", "Solstice Keep", "PlayStation", "Action RPG", "Climb a moving fortress during a never-ending eclipse. Master deliberate duels and uncover the bargain that keeps the citadel in the sky.", 4499, 70, 2124},
	{"glass-meridian", "Glass Meridian", "Steam", "Puzzle", "Cross an arctic desert where light behaves like matter. Shape paths through reflective ruins in a quiet, first-person journey.", 1999, 63, 524},
	{"signal-below", "Signal Below", "Steam", "Adventure", "Dive beneath a remote research outpost to trace a returning signal. Navigate the reef by sound and bring back fragments from its buried past.", 2299, 55, 624},
}

func seed(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM home_campaigns").Scan(&exists); err != nil {
		return err
	}
	if exists != 0 {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sellers VALUES ('pixel-vault','Pixel Vault',99,12940),
		('level-cache','Level Cache',98,8120),('byte-bazaar','Byte Bazaar',97,5690),
		('loot-station','Loot Station',99,3440)
	`); err != nil {
		return err
	}
	for _, p := range demoProducts {
		if _, err := tx.ExecContext(ctx, "INSERT INTO products VALUES (?,?,?,?,?,?,?,?,?)", p.slug, p.title, p.platform,
			p.genre, "Standard Edition", p.description, "/art/"+p.slug+".webp", p.retail, p.popularity); err != nil {
			return err
		}
		fixtures := []struct {
			suffix, seller, region string
			base, fee, stock       int
		}{
			{"vault", "pixel-vault", "GLOBAL", p.price, 125, 24},
			{"cache", "level-cache", "EU", p.price - 100, 59, 18},
			{"bazaar", "byte-bazaar", "NA", p.price - 160, 329, 15},
			{"loot", "loot-station", "UK", p.price - 170, 95, 12},
		}
		if p.slug == "neon-divide" {
			fixtures = append(fixtures, struct {
				suffix, seller, region string
				base, fee, stock       int
			}{
				"last-key", "loot-station", "GLOBAL", 1599, 420, 1,
			})
		}
		for _, offer := range fixtures {
			id := p.slug + "-" + offer.suffix
			if _, err := tx.ExecContext(ctx, "INSERT INTO offers VALUES (?,?,?,?,?,?)", id, p.slug, offer.seller, offer.region, offer.base, offer.fee); err != nil {
				return err
			}
			// A parameterized recursive CTE inserts the full stock batch in one statement.
			if _, err := tx.ExecContext(ctx, `
				WITH RECURSIVE supply(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM supply WHERE n < ?)
				INSERT INTO inventory_keys(offer_id, code)
				SELECT ?, 'DEMO-' || upper(hex(randomblob(4))) || '-' || upper(hex(randomblob(6))) FROM supply
			`, offer.stock, id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO home_campaigns VALUES (1,'neon-divide','Featured release','Neon Divide',
			'Enter a rain-soaked megacity where every choice leaves a mark.','/art/neon-hero.webp','Explore Neon Divide');
		INSERT INTO home_collections VALUES
			('trending','Trending now','The games players are coming back for.'),
			('deals','Deals worth playing','Save on your next game with prices that include fees.');
	`); err != nil {
		return err
	}
	return tx.Commit()
}
