# Checkpoint

Checkpoint is a digital game-key marketplace for the Eneba Intern Assignment 2027. It uses React and TypeScript, Go, and SQLite. The store, games, sellers, prices, and keys are a self-contained fictional demo.

**What to look at first:** Open **Neon Divide**, keep Europe as the activation region, and compare the eligible offers. The cheapest list price is €15.99, but that seller’s fee takes its total to €20.19. The recommended offer is €17.33 all-in. A reviewer can purchase with a one-click individual demo account and see the resulting key in order history.

## Two-minute review

1. Search for `neon dvie` from the header. Open the match, inspect the fee comparison, and expand **Show other offers** to see why some sellers are unavailable for Europe.
2. Add the lowest all-in offer to the cart. Continue to checkout and choose **Continue with a demo account**. It creates a separate account for this browser.
3. Choose **Decline payment** once. The basket stays available. Switch to **Approve payment**, view the game key, and open **Order history** to retrieve it again.
4. To reproduce the final-key race in a clean fixture, run `go test -race -v ./internal/market -run TestLastKeyRaceAndRetry`. Two independent buyers receive valid quotes for the same final key and submit concurrently. One receives a key, the other sees a cart conflict. A retry of the winning request returns the original receipt and key.

## Run locally

Requires Go 1.25 or newer and Node.js 22.12 or newer.

```sh
npm --prefix web ci
npm --prefix web run build
go run ./cmd/checkpoint
```

Open [the local storefront](http://127.0.0.1:8080). The server creates and seeds `checkpoint.db` on first boot. To develop the React app with hot reload, keep Go running and execute `npm --prefix web run dev` in another terminal. Vite proxies the API to Go.

```sh
go vet ./...
go test -race -v ./...
```

## How it works

| Area | Behavior |
| --- | --- |
| Homepage | The campaign, trending games, and deals have separate REST endpoints. The campaign and collection metadata come from SQLite. The trending query orders seeded popularity, and the deals query uses current compatible prices and stock. Each block loads and retries independently. |
| Search and store | URLs carry the query, filters, and sort. Exact matches rank ahead of prefixes, substrings, and bounded token edit distance. For a small curated catalog, deterministic in-process ranking is simple to test. SQLite supplies prices and availability for filtering. |
| Offer ranking | Eligible offers sort by base price plus fee, then seller rating and offer ID. Every offer carries its activation region and remaining stock. The buyer can inspect blocked offers and the reason each one is unavailable. Money is represented as integer cents across the purchase path. |
| Checkout | Go signs a short-lived quote with the account, activation region, offer IDs, base prices, and fees. A SQLite write transaction checks the quote again, records the order, claims each key, and records the receipt lines. Any failure rolls the transaction back. A unique quote nonce prevents a second successful payment from the same quote. |
| Recovery | Each payment attempt has an idempotency key scoped to its account. A retry can recover a committed result after the quote expires. Basket changes, price changes, unavailable stock, declined payments, and interrupted requests have explicit paths in the UI. |
| Accounts | Passwords use bcrypt. The server stores hashes of session tokens, verifies order ownership, and issues HTTP-only cookies. Demo accounts have individual sessions and no password login. |

```mermaid
sequenceDiagram
    actor Buyer
    participant App as React
    participant API as Go
    participant DB as SQLite
    Buyer->>App: Choose a seller and review checkout
    App->>API: Request quote for cart and region
    API->>DB: Read current prices and stock
    API-->>App: Signed quote
    Buyer->>App: Run test payment
    App->>API: Quote + idempotency key
    API->>DB: Begin write transaction and look up attempt
    alt Prior payment committed
        DB-->>API: Original receipt
    else Current quote and available stock
        API->>DB: Claim keys and commit receipt
    else Decline, stale quote, or missing stock
        API->>DB: Roll back
    end
    API-->>App: Receipt or actionable error
```

### Scope decisions

The Go process owns both the API and the built frontend. One origin simplifies cookie handling and one container keeps the deployment easy to review. The inventory path deliberately uses a single SQLite writer. A larger catalog could move fuzzy candidate retrieval into a search index while preserving ranking fixtures.

The simulation approves or declines inline, so the inventory claim and receipt can commit together. With an external payment provider, use durable payment state, signed provider events, retryable fulfillment and an explicit compensation policy. The demo supports one key per selected offer, nine fictional games, three buyer activation regions and EUR.

## Render deployment

The Dockerfile builds the React frontend and Go server, then runs the service as a non-root user. Import `render.yaml` as a Blueprint or create a free Docker web service from this repository. Verify `/healthz` on the public URL and complete one simulated order there before submitting. Public HTTPS sets `APP_HTTPS=true`, and the Blueprint generates `QUOTE_SECRET`. Render’s free filesystem is ephemeral, so accounts, inventory and receipts can reset when the service restarts. A local SQLite file persists across normal local restarts. [Render free-tier documentation](https://render.com/docs/free)

## Original artwork

The built-in image generation tool created the hero and a nine-tile cover atlas. The final WebP assets are in [web/public/art](web/public/art/). The full chat transcript is supplied separately from the source repository.

<details>
<summary>Image generation prompts</summary>

**Hero**

Use case: stylized-concept. A 3:2 panoramic web hero artwork for an original independent sci-fi game named Neon Divide. Create cinematic premium game key art with NO text or logo: a lone futuristic courier on the right, shown from behind and in profile in dark matte techwear and a short angular coat, fluorescent magenta accent and pale cyan visor, facing a layered near-future city in rainy dusk. Monumental dark city shapes, expressive fractured long-exposure trails, lavender and electric pink street glow, a few warm vermilion highlights, ink-black shadows. Head and shoulders in the top right half with enough full-body silhouette to read, strongly deliberate art direction. The left 42% needs mostly dark inky negative space and sparse city haze for large white UI copy placed later. The whole composition should be wide and readable, high quality detailed digital matte painting, largely purple and ink blue. No words, no lettering, no typography, no watermark, no known characters or franchises.

**Cover atlas**

Use case: stylized-concept. A single square sprite atlas of NINE game key-art thumbnails in a mathematically even 3 by 3 grid. Every cell exactly one third of the width and height, full-bleed with straight horizontal and vertical boundaries and NO gutters, borders, graphics, labels, letters or text. Each centered composition must work in its own separate thumbnail. Think editorial indie game digital matte painting, richly detailed with clear foreground silhouettes and highly differentiated palette. Row one left to right: Neon Divide, black techwear courier against a vivid cyan and pink rain-soaked cyberpunk street; Ashfall Protocol, tiny orange armored explorer in a dusty vermilion volcano/ash battlefield, dramatic vertical flare; Hollow Circuit, silver astronaut approaching a glitching lime green ring inside an abandoned black orbital tunnel. Row two left to right: Iron Reverie, towering blue steel mech in a stormy cobalt military landscape; Verdant Ghost, mysterious hooded botanist reaching a magenta flower in a jade tropical ruin; Blackwater Drift, small racing vehicle on a wet hyperreal road at purple midnight, pale green headlights and turquoise mist. Row three left to right: Solstice Keep, solitary knight and floating citadel under a gold eclipse with golden clouds; Glass Meridian, a luminous violet glass monolith on an arctic desert with powder-blue shadows; Signal Below, rust-colored diver exploring a burned-orange coral cave with one flashlight beam. Each individual crop original, strong varied colors, avoids any well-known franchise visual, absolutely no text.

</details>
