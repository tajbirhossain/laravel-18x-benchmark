# I ran Laravel's "18x faster" test on a cheap VPS

Laravel says [Laravel Rust](https://laravel.com/rust) handles **18x the peak throughput** of Laravel PHP (1,774 vs 97 req/s). This repo holds the run scripts, load tool and raw results from re-running [Laravel's own benchmark](https://github.com/laravel/laravel-framework-benchmarking-2026) on one small VPS.

## Results (5 December 2026)

| Setup | Port | Peak req/s | p50 at 50 req/s | p95 at 50 req/s | Highest app memory at 50 req/s | Highest app CPU at 50 req/s |
|---|---|---|---|---|---|---|
| PHP-FPM + nginx | 8081 | 67.0 | 58.1 ms | 76.8 ms | 190.8 MB | 90% |
| Octane + FrankenPHP | 8082 | 81.8 | 52.8 ms | 70.2 ms | 197.8 MB | 78% |
| Laravel Go | 8083 | 1,242.6 | 39.5 ms | 44.7 ms | 30.4 MB | 14% |
| Laravel Rust | 8084 | 1,235.8 | 38.6 ms | 43.1 ms | 25.0 MB | 8% |

Rust reached **15.1x** Octane and **18.4x** PHP-FPM. Go matched Rust.

"Peak" is Laravel's definition: the busiest full 10-second window with zero HTTP failures. CPU is a percentage of the app's one vCPU. One run per setup and profile.

## Setup

- **Server:** $5 VPS, 2 vCPU, 4 GB RAM. The app is capped at 1 vCPU ([`config/bench.slice`](config/bench.slice)).
- **Load generator:** a separate machine (4-core GitHub Codespace, US East, about 35 ms from the VPS) running k6.
- **Apps:** the four from Laravel's benchmark repo, served by PHP 8.5 (FPM and Octane), Go and Rust, with MySQL on the same VPS. Octane runs 4 workers. One app runs at a time.
- **Profiles:** a 10-minute ramp from 1 to 2,000 req/s, and a 5-minute steady run at 50 req/s.

## Differences from Laravel's run

- Plain HTTP (through a local gzip edge) instead of HTTPS.
- The database is on the same server as the app.
- The ramp takes 10 minutes instead of 20. These runs are saved as `*-quick-*` because they use a shortened ramp profile added to Laravel's script.
- A small VPS, not Laravel Cloud. Compare ratios between setups, not raw numbers.

## What's here

| Path | What it is |
|---|---|
| [`bin/bench`](bin/bench) | On the VPS: starts one app at a time, measures memory and CPU |
| [`bin/remote-run`](bin/remote-run) | From your PC: one profile for one app |
| [`bin/run-all`](bin/run-all) | All four apps, ramp then steady |
| [`bin/run`](bin/run) | Alternative with k6 on the VPS itself (not used for the results above) |
| [`loadgen/`](loadgen) | On the load machine: runs k6, then computes Laravel's numbers |
| [`results/`](results) | k6 reports, summaries and per-second memory and CPU for every run |

**Not included:** the server setup (installing the four apps, nginx, PHP-FPM and MySQL), so these scripts alone don't rebuild the server. The k6 script is Laravel's; each result folder has the copy that run used.

## Running it

With a server already set up as `bin/bench` expects (apps in `/opt/lfb`, nginx configs in `/opt/bench/nginx`), create `bench.env` (git-ignored):

```bash
VPS=root@your-server-ip
CS=your-codespace-name
SSH="ssh -i ~/.ssh/your_key"
GH=gh
```

Copy `loadgen/` and Laravel's `k6/benchmark.js` to `~/loadgen` on the load machine, build `loadgen/analyze` there as `~/loadgen/analyze-results`, add a `bench-vps` line for your server to its `/etc/hosts`, then:

```bash
bin/run-all half
```

Not sponsored. Found something unfair? Open an issue.
