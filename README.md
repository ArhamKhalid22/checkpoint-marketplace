# Checkpoint

> **Marketplace lab** · [Open the advanced demo](https://checkpoint-marketplace-lab.onrender.com/) · [What changed and how to try it](docs/ADVANCED.md) · [Stable internship source](https://github.com/ArhamKhalid22/checkpoint-marketplace/tree/70a1d2f)
>
> [Watch the 34-second demo](https://raw.githubusercontent.com/ArhamKhalid22/checkpoint-marketplace/codex/marketplace-lab/docs/Google-Stripe-Demo.mp4) · [Try Google sign-up and Stripe checkout](docs/PROVIDER_DEMO.md). [Connect Google OAuth and Stripe test mode](docs/CONNECT_PROVIDERS.md) · [Check provider status](https://checkpoint-marketplace-lab.onrender.com/setup). With no credentials the lab runs an isolated simulation. The provider executable uses Google OAuth and Stripe-hosted test checkout when configured.
>
> Run this branch locally for price history, wishlist alerts, purchase requests, explainable rankings, dispute evidence, seller analytics, bounded repricing, creator storefronts and operations metrics. The original internship demo runs the reviewed assignment on main. The separate lab uses its own disposable data.

Checkpoint is a digital game-key marketplace for the Eneba Intern Assignment 2027. It uses React, TypeScript, Go, and PostgreSQL. The games, prices, sellers and keys are fictional.

> **Demo only.** Checkpoint does not process real payments, onboard real sellers, or provide real game keys. Checkout defaults to a simulator. An isolated Stripe sandbox is optional. Do not use it to sell to customers or enter payment details. See the [production readiness audit](docs/PRODUCTION_READINESS.md) and [differentiation audit](docs/DIFFERENTIATION_AUDIT.md) for the gaps, phases, and required owner setup.

[Open the public demo](https://checkpoint-marketplace.onrender.com/) · [English and Lithuanian FAQ](https://checkpoint-marketplace.onrender.com/help) · [Sandbox operator guide](docs/SANDBOX.md)

The assistant answers from the bilingual FAQ and current regional catalog without any AI key. Optional AI matching sends the current question and public record labels to OpenAI after a visitor selects it. Customer accounts, orders and key delivery stay outside the assistant.

**Start with Neon Divide.** The cheapest list price is €15.99, but that seller’s fee takes its total to €20.19. The lowest total that activates in Europe is €17.33. Add it to the cart and use an individual demo account to see a declined payment, retry and key delivery.

## Run locally

```sh
docker compose up --build
```

Open [the local storefront](http://127.0.0.1:8080/). The server applies its migrations and seeds the catalog on first startup. Compose keeps the database in a named volume.

For optional two-step sign-in, provider testing, inventory encryption and staff access see the [operator guide](docs/SANDBOX.md).

For host development, start only PostgreSQL with `docker compose up -d db`. Use Go 1.26.12 or newer and Node.js 22.12 or newer.

```sh
npm --prefix web ci
npm --prefix web run build
DATABASE_URL='postgresql://checkpoint:checkpoint@127.0.0.1:5432/checkpoint?sslmode=disable' go run ./cmd/checkpoint
```

With Go running, `npm --prefix web run dev` enables frontend hot reload. [.env.example](.env.example) lists the available settings.

## Two-minute review

1. Search for `neon dvie` from the header and open the match. Compare seller totals with listed fees included. Expand **Show other offers** to inspect incompatible offers. Seller verification and performance history are not recorded in this demo.
2. Add the lowest eligible offer to the cart. Continue to checkout and choose **Continue with a demo account**.
3. Run **Decline payment**, then switch to **Approve payment**. Open order history to retrieve the same key and inspect its Key Passport. The seeded demo has no seller verification or supplier provenance records.
4. Check a country and gaming account on a product. Unreviewed inventory returns an unknown result. Ask the assistant about Neon Divide, then start a private support request from an order.
5. Register a separate test account for device management and authenticator setup. The simulator guest does not need an email or a personal password.
6. Reproduce the final-key race with `go test -race -v ./internal/market -run TestLastKeyRaceAndRetry` after setting `CHECKPOINT_TEST_DATABASE_URL`. Two independent buyers receive valid quotes for one key. One gets a receipt, the other gets a cart conflict. A replay returns the original receipt.

## Verify

Use a PostgreSQL connection with permission to create and drop disposable test schemas. For the local Compose database, the following commands test the production-built frontend against the real API.

```sh
export CHECKPOINT_TEST_DATABASE_URL='postgresql://checkpoint:checkpoint@127.0.0.1:5432/checkpoint?sslmode=disable'
go vet ./...
go test -race -v ./...
npm --prefix web test
npm --prefix web exec -- playwright install chromium
npm --prefix web run test:e2e
```

[Architecture](docs/ARCHITECTURE.md) · [Decision log](docs/DECISION_LOG.md) · [REST API and OpenAPI](docs/API.md) · [Lithuania trust-evidence and tax launch policy](docs/TRUST_EVIDENCE_POLICY.md) · [Test report](docs/TEST_REPORT.md) · [50-question interview guide](docs/INTERVIEW_GUIDE.md)

## Deploy on Render

Import the repository as a Blueprint using [render.yaml](render.yaml). It declares a free Docker web service and a private free PostgreSQL 18 instance. The Blueprint sets Secure cookies, generates a signing secret and injects the database URL. The Go process serves the built UI and API on one origin. Verify `/healthz` and complete a simulated purchase on the public URL before submitting.

Free web compute cold-starts after idle time. Checkout data survives web restarts because PostgreSQL is separate. Render’s free PostgreSQL database expires after 30 days. If the demo needs to outlive that window, create a free Render web service from the same Dockerfile and set `DATABASE_URL` to a separate PostgreSQL provider that supports `pg_trgm`, `APP_HTTPS=true` and a stable random `QUOTE_SECRET`. Keep the connection string in the hosting dashboard. [Render free-tier documentation](https://render.com/docs/free)

## Original artwork

The built-in image generation tool created the hero and a nine-tile cover atlas. The final WebP assets are in [web/public/art](web/public/art/). The full chat transcript is supplied separately from the source repository.

<details>
<summary>Image generation prompts</summary>

**Hero**

Use case: stylized-concept. A 3:2 panoramic web hero artwork for an original independent sci-fi game named Neon Divide. Create cinematic premium game key art with NO text or logo: a lone futuristic courier on the right, shown from behind and in profile in dark matte techwear and a short angular coat, fluorescent magenta accent and pale cyan visor, facing a layered near-future city in rainy dusk. Monumental dark city shapes, expressive fractured long-exposure trails, lavender and electric pink street glow, a few warm vermilion highlights, ink-black shadows. Head and shoulders in the top right half with enough full-body silhouette to read, strongly deliberate art direction. The left 42% needs mostly dark inky negative space and sparse city haze for large white UI copy placed later. The whole composition should be wide and readable, high quality detailed digital matte painting, largely purple and ink blue. No words, no lettering, no typography, no watermark, no known characters or franchises.

**Cover atlas**

Use case: stylized-concept. A single square sprite atlas of NINE game key-art thumbnails in a mathematically even 3 by 3 grid. Every cell exactly one third of the width and height, full-bleed with straight horizontal and vertical boundaries and NO gutters, borders, graphics, labels, letters or text. Each centered composition must work in its own separate thumbnail. Think editorial indie game digital matte painting, richly detailed with clear foreground silhouettes and highly differentiated palette. Row one left to right: Neon Divide, black techwear courier against a vivid cyan and pink rain-soaked cyberpunk street; Ashfall Protocol, tiny orange armored explorer in a dusty vermilion volcano/ash battlefield, dramatic vertical flare; Hollow Circuit, silver astronaut approaching a glitching lime green ring inside an abandoned black orbital tunnel. Row two left to right: Iron Reverie, towering blue steel mech in a stormy cobalt military landscape; Verdant Ghost, mysterious hooded botanist reaching a magenta flower in a jade tropical ruin; Blackwater Drift, small racing vehicle on a wet hyperreal road at purple midnight, pale green headlights and turquoise mist. Row three left to right: Solstice Keep, solitary knight and floating citadel under a gold eclipse with golden clouds; Glass Meridian, a luminous violet glass monolith on an arctic desert with powder-blue shadows; Signal Below, rust-colored diver exploring a burned-orange coral cave with one flashlight beam. Each individual crop original, strong varied colors, avoids any well-known franchise visual, absolutely no text.

</details>
