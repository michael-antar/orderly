# Orderly

Log and rank your experiences.

## About

I am not a fan of the traditional 5-star rating system. Star ratings are often inflated, subjective, and lack the context to create a truly meaningful, ordered list. This application solves that problem by providing a personalized ranking system that helps you discover what you truly think is best.

The ideal user is anyone who loves to track and rank their experiences. Whether you want to organize a single category or track everything you see, eat, and read, Orderly provides the tools to create a definitive, personal list of your favorites. With features like custom tagging and dynamic data schemas, the system is designed to be completely personal and adaptable to the way you see the world.

![Main Page](docs/main_page.png)

## Key Features

- **Head-to-Head Ranking**: Utilizes a Glicko-1 rating system with confidence tracking to create a true, ordered list.
- **Smart Calibration**: New items are quickly placed in their approximate rank via an adaptive binary-search calibration process.
- **Custom Categories**: Categories are fully dynamic. Start with defaults (movies, shows, books, albums, and restaurants), edit them, or build completely custom categories from scratch.
- **Advanced Sorting & Filtering**: Organize, sort, and filter your ranked items based on custom tags and your specific dynamic fields.
- **List Sharing**: Copy your ranked list to the clipboard with customizable toggles for what info to include, filtered or sorted views, and a top-X limit.
- **Responsive Design**: Fully usable on both desktop and mobile.
- **Secure & Private**: All data is tied to a user's private account.

## Tech Stack

- **Frontend**: React, TypeScript, Vite
- **UI**: shadcn, Tailwind CSS
- **Backend & Database**: Supabase (Auth, Postgres, Database Functions)
- **State Management**: React Context & Custom Hooks

## Technical Details

### The Glicko-1 Rating System

The core feature of this application is the ranking system. Items are compared head-to-head using the **Glicko-1 rating system**, an improvement over Elo that tracks a _Ratings Deviation_ (RD) alongside each item's rating. RD represents confidence in the rating — a high RD means the rating is uncertain, while a low RD means it is well-established.

> This is the same rating system used by _Chess.com_ and _Pokemon Showdown_ (And games like _Counter Strike_ and _Dota_ use a variation called _Glicko-2_)

**Expected Score**: The probability of one item winning against another, weighted by both items' confidence.

$$
E_A = \frac{1}{1 + 10^{-g(RD_B) \cdot (R_A - R_B) / 400}}
$$

$$
g(RD) = \frac{1}{\sqrt{1 + 3q^2 \cdot RD^2 / \pi^2}}
$$

> Where $q = \ln(10)/400$, $R_A$ and $R_B$ are ratings, and $RD_B$ is the opponent's ratings deviation

**Rating Update**: An item's new rating after a comparison.

$$
R'_A = R_A + \frac{q}{\frac{1}{RD_A^2} + \frac{1}{d^2}} \cdot g(RD_B) \cdot (S_A - E_A)
$$

> Where $d^2 = 1 / (q^2 \cdot g(RD_B)^2 \cdot E_A \cdot (1 - E_A))$ and $S_A$ is the actual score (1 for a win, 0 for a loss)

**Ratings Deviation Update**: Confidence tightens after each comparison.

$$
RD'_A = \sqrt{\frac{1}{\frac{1}{RD_A^2} + \frac{1}{d^2}}}
$$

**Time Decay**: If an item has not been compared recently, its RD gradually increases back toward the maximum (350), reflecting growing uncertainty.

$$
RD_{\text{current}} = \min\left(350,\; \sqrt{RD_{\text{old}}^2 + c^2 \cdot t}\right)
$$

> Where $c = \sqrt{(350^2 - 30^2) / 90}$ and $t$ is the number of elapsed rating periods (days). In my setup, it would take _90 days of inactivity_ for an item with the minimum RD (30) to reach maximum RD, and it would take a moderately established item ($RD = 200$) roughly 61 days.

### Comparison Seeding

To keep the ranking system healthy and accurate, item matchups are generated using two distinct modes.

#### Calibration (Adaptive Binary Search)

New items are put through 3 calibration matchups using a binary search strategy. Each round narrows the search range based on whether the new item won or lost, with positional jitter to avoid always matching against the same "gatekeeper" items. This quickly estimates where a new item belongs.

**Jitter**: Each opponent pick targets the midpoint of the current search range, then applies a random offset of ±25% of that range (minimum ±1), clamped to stay within bounds:

$$
\text{jitter} = \max\left(1,\; \left\lceil 0.25 \times (high - low + 1) \right\rceil\right)
$$

$$
\text{opponent} = \text{clamp}\left(\left\lfloor \frac{low + high}{2} \right\rfloor + \text{Uniform}(-\text{jitter},\; \text{jitter}),\; low,\; high\right)
$$

#### Normal Comparison (Three-Tier Seeding)

The system generates a queue of up to 100 unique comparisons using three tiers:

**Uncertain pairs** (up to 20): Items with high RD (low confidence) are prioritized because their ratings benefit most from additional data. An item is considered uncertain when its RD exceeds both the category average and a minimum floor:

$$
RD_i > \max\left(\overline{RD},\; 100\right)
$$

**Similar pairs** (up to ~65): Items that are close in rating or list position. The similarity threshold is dynamic, based on the category's average RD — items whose confidence intervals overlap are still meaningfully comparable:

$$
\text{threshold} = \max\left(200,\; \left\lfloor 1.5 \times \overline{RD} + 0.5 \right\rfloor\right)
$$

> A pair is included if their index distance ≤ 2 or $|R_A - R_B| \leq \text{threshold}$

**Random pairs** (remainder): Random matchups to prevent stagnation and allow for major upsets.

### Database Schema

The database is designed around a central `items` table, which stores the core information for every entity a user can rank.

Instead of rigid, category-specific tables, Orderly utilizes a dynamic schema approach. A `category_definitions` table stores the custom field configurations (the schema) for each category. The `items` table then uses a flexible JSON data column to store the specific properties of an item based on its category's schema.

Each item also tracks a `rd` (Ratings Deviation) value representing rating confidence and a `last_compared_at` timestamp used for time-based RD decay.

A `tags` table and a many-to-many `item_tags` junction table provide the flexible tagging system. Finally, a `comparisons` table logs the history of every matchup, including RD snapshots before and after each comparison.

![Database Schema](docs/database_schema.png)

## Roadmap

### Location Field Type

Currently, the `location` field type stores and displays an address string. In a future update, it will be expanded into a fully spatial feature:

- **Geocoding**: Addresses are converted to coordinates via the OpenCage or Nominatim free tier, with **address autocomplete** to assist input.
- **Distance Calculation**: The **Haversine Formula** calculates straight-line distance between the user (via the Geolocation API) and each item's coordinates.

$$
a = \sin^2\left(\dfrac{\Delta\phi}{2}\right) + \cos(\phi_1) \cdot \cos(\phi_2) \cdot \sin^2\left(\dfrac{\Delta\lambda}{2}\right)
$$

$$
d = 2R \cdot \text{atan2}\left(\sqrt{a},\, \sqrt{1 - a}\right)
$$

- **Distance-Aware Sorting**: Categories with a location field gain a custom sort mode that blends an item's _quality_ (rating) with _convenience_ (proximity). A slider lets the user control the weight of each factor, applied via an S-curve so extreme preferences are handled gracefully.
- **Range Filtering**: Items can be filtered to only show locations within a specified distance.

### Semantic / Fuzzy Search

A global search bar in the header will allow searching across all items in any category. As the user types, results appear in a dropdown and can be clicked to open the item's details. A category selector allows scoping the search to a single category.

Search will use **fuzzy matching** with **Levenshtein distance** to handle typos and slight misspellings, ensuring relevant results even with imperfect input.

### Matchup History

View the real-time rise and fall of items as a graph.

## Getting Started

This project uses Supabase for its backend and database. As the database contains sensitive user data, the production keys are not included in this repository. To run this project locally, you will need to set up your own Supabase project.

1. Clone the repositiory: `git clone https://github.com/michael-antar/orderly.git`
2. From the repo root, run `cd web && npm install`.
3. Set up your environment:
   - Create a new file in the root of the project named `.env.local`
   - Add your Supabase Project URL and Anon Key to this file:

     ```
     VITE_SUPABASE_URL=YOUR_SUPABASE_URL
     VITE_SUPABASE_ANON_KEY=YOUR_SUPABASE_ANON_KEY
     ```

4. Apply the database schema:
   - Install the [Supabase CLI](https://supabase.com/docs/guides/cli/getting-started)
   - From the repository root, link to your project: `supabase link`
   - Push the migrations: `npm run db:push`

## Usage

Run these commands from `web/`.

- Start the development server: `npm run dev`, then open `http://localhost:5173/app/`
- Build for production: `npm run build`
- Format the SPA with Prettier: `npx prettier --write .`
- Push database migrations: `npm run db:push`
- Create a new migration: `npm run db:new <name>`
- Generate TypeScript types from the database: `npm run db:types`
