# Checkpoint interview guide

Open the app and narrate the Neon Divide checkout first. Search for `neon dvie`, explain where €17.33 comes from, and open the test that runs two buyers against one key. Point to the code behind each claim. This guide describes the checked-in implementation.

## Architecture and product

1. **What problem does Checkpoint solve?** It helps a buyer choose a compatible digital game key from competing sellers. The buyer can compare what they will actually pay before entering checkout.
2. **Why build a modular monolith?** One Go process serves the API and the finished React build. It is straightforward to run, and the API and UI can use cookies on one origin. The code still divides catalog, auth and checkout into separate files.
3. **Why Go's standard router?** The standard router provides method matching and path parameters. The small API needs a common request wrapper and a few auth helpers. A framework would be worth revisiting if the project needed more conventions across teams.
4. **Why use custom CSS?** The existing stylesheet already encodes the design and breakpoints. The important choice is consistent behavior and visible focus across all pages. Tailwind is an alternative way to organize those same styles.
5. **How is the homepage dynamic?** Hero, trending and deals each request their own endpoint. Campaign copy and collection metadata come from PostgreSQL, and collection products use live offer data.
6. **What happens when one homepage block fails?** That block renders an error with a retry action. The other blocks have separate requests and continue to render.
7. **Why are search and filters encoded in the URL?** Buyers can reload or share the same catalog view, and browser back/forward makes sense. The catalog component converts those parameters into a typed request to Go.
8. **Where does the cart live?** React stores offer IDs, a cart revision and the region in local browser storage. Tabs pick up changes through storage events. Go recomputes prices and eligibility and uses the signed cart revision to recognize an already-paid basket.

## Data and search

9. **Why move from SQLite to PostgreSQL?** The prototype used SQLite's single writer. PostgreSQL lets unrelated checkouts write concurrently and keeps inventory and order history outside the web container.
10. **How are a product, seller and offer different?** A product is the game being sold. A seller can list several offers, each of which prices a product for one activation region. An offer owns several individual key rows.
11. **What makes a key available?** Its `order_id` is null. A partial index covers unclaimed keys so the database has a useful path when counting or selecting stock.
12. **What does a versioned migration do?** It changes database structure once. The server records its checksum and applies new migration files in order. Editing an applied file fails startup so deployments do not drift silently.
13. **How is seed data different from a migration?** Migrations create the schema and indexes. Seeding populates a playable demo and checks for existing campaign data before inserting, so a web restart cannot refill sold stock.
14. **What is a trigram?** It is a group of three consecutive characters. PostgreSQL's `pg_trgm` finds candidates with overlapping groups even if some letters differ.
15. **Why keep Go ranking as well?** Go makes exact, prefix and substring matches rank predictably. Its edit-distance scorer also understands common typos such as swapped neighboring letters.
16. **How does the app handle accents and punctuation?** Go lowercases, strips accent marks and converts punctuation to spaces. The seed stores the same normalized title that search compares.
17. **What is the search fallback?** When PostgreSQL candidates yield no accepted match, Go tries the most popular 128 rows that satisfy the platform scope. It keeps short-catalog recall useful without an unlimited second pass.
18. **How would you make search work for a much larger catalog?** Add pagination, measure recall with labeled queries, and cap and tune retrieval. I would inspect representative query plans before changing the ranking.

## Pricing, transactions and failure

19. **Why use integer cents?** Integer addition is exact for amounts like €16.74 and €0.59. Go adds 1674 and 59, and React formats the result as €17.33.
20. **How is the recommended offer selected?** The backend orders offers by total including the listed fee and then offer ID. The product page picks the first in-stock offer compatible with the selected activation region. Seller performance signals are withheld because the repository only had fictional seed values. Tax and country-account rules are not configured.
21. **What is the price example a reviewer should try?** In Europe, the €15.99 listing has a €4.20 fee, so it totals €20.19. The €16.74 listing has a €0.59 fee and totals €17.33.
22. **What does a quote contain?** It binds the account, region, nonce, expiry, cart revision and the offer IDs, base prices and fees. Go signs the payload so changes invalidate the signature.
23. **Why does the quote last five minutes?** It gives the buyer time to review and prevents a stale confirmation from being actionable indefinitely. Stock is checked again when the buyer pays.
24. **Does a quote reserve a key?** A quote only records the current terms. A pending quote can lose the final key to another buyer; the payment request gets a conflict and asks the user to review the cart.
25. **What is a database transaction here?** It groups the order, key claims and receipt rows into one unit. Commit makes the full result durable, and rollback removes partial writes.
26. **Why lock the buyer row?** Two retries for the same account can arrive together. The second waits, then sees the attempt the first stored and replays its receipt.
27. **Why lock offer rows in ID order?** Two carts can share offers in opposite display orders. Acquiring them in a shared order prevents that pair of checkouts from waiting on each other in a cycle.
28. **Why use `FOR NO KEY UPDATE`?** It serializes checkouts that lock the same buyer or offer row. It is weaker than a full update lock when other work needs only to reference that row.
29. **How does the losing buyer see that the final key disappeared?** The cart read runs after acquiring the offer lock. At Read Committed isolation, that new statement sees the winner's committed key claim and reports a stale cart.
30. **What if another write path appears later?** The conditional key update requires an unclaimed key, and the order-line constraint prevents assigning one key to multiple receipt lines. New writers still need to follow the same locking protocol.
31. **What is the idempotency key?** It identifies one payment attempt for one account. The same key and payload return the original order; changing the payload with that key is a conflict.
32. **How do you recover a successful checkout when the response is lost?** The browser keeps the token, action and attempt ID in session storage for the original buyer. If the session expires, the buyer signs back into that account and resends the same attempt. Go looks up its receipt before checking quote expiry. A separate approval for the same cart revision can also recover the receipt.
33. **What proves rollback is real?** An integration test forces PostgreSQL to reject the second receipt line after writes have started. It then verifies zero orders and claimed keys remain, removes the test trigger and retries successfully.
34. **How would real payments change this design?** The payment provider cannot join the local transaction. The app would need persistent payment states, verified provider events, retryable fulfillment and an explicit compensation policy.

## Authentication and boundaries

35. **What is in the session cookie?** A random opaque value. The database stores its SHA-256 hash and expiration, which the server uses to resolve an account.
36. **Why bcrypt for passwords and SHA-256 for sessions?** Passwords may be guessable, so bcrypt intentionally makes each check expensive. Session tokens already have high entropy and need a fast lookup hash.
37. **What do HttpOnly, SameSite and Secure do?** HttpOnly keeps scripts from reading the cookie through normal browser APIs. SameSite restricts some cross-site sends. Secure sends the cookie only over HTTPS on the hosted app.
38. **Why is order authorization in the query?** The query matches both the receipt ID and the user from the verified cookie. Knowing a receipt ID gives another user no access.
39. **How are SQL inputs and bad requests handled?** User inputs go through bound query parameters. The handler requires JSON objects for POST, rejects unknown fields and limits body size. Checkout accepts offer IDs and a signed quote instead of caller-supplied prices.
40. **Why are demo accounts per browser session?** Reviewers do not share credentials or see each other's orders. The one-click button generates a new account with a separate session cookie.
41. **How does sign-out work?** Go deletes the current session token and clears the cookie. The browser navigates home and loads fresh app state.

## Verification and release

42. **What do Go tests prove that frontend tests cannot?** Go integration tests use actual PostgreSQL transactions and isolated schemas. They run concurrent requests, inspect rollback and check that another account cannot access a receipt.
43. **What does Vitest cover?** It checks client data behavior: URL encoding, money formatting, region compatibility and structured API errors. It avoids starting the server for those small questions.
44. **What does Playwright cover?** It drives the production-built app and real backend through search, seller comparison, cart, checkout, history and authentication. A mobile project exercises filtering and a region change that blocks checkout.
45. **Does Go's race detector prove the SQL locks are correct?** The race detector checks concurrent memory access in Go. The HTTP race fixtures and database assertions verify the separate business invariant.
46. **How does the health check work?** `/healthz` checks whether the database connection responds. It returns 503 when it cannot. That is a readiness check; a browser purchase still verifies more of the app.
47. **Why build one Docker image?** The frontend is compiled into static assets and copied alongside the Go binary. Deploying them together gives the UI and API the same origin and release version.
48. **What do the free-tier limits mean for reviewers?** The first request after inactivity may wait for compute to start. A separate PostgreSQL service keeps order data across web restarts. The free Render database has a documented 30-day expiration.
49. **Which technical limitation would you address first after submission?** Improve search and availability measurement with representative data. If payment becomes real, implement a durable payment workflow and protected key storage before accepting money.
50. **What did AI contribute, and how should you defend the result?** Codex helped design, build, review, and test the project. The real conversation is attached. Be ready to trace one price through the API, explain both lock levels, and run and explain a failure test yourself.
