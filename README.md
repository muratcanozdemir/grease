# grease

grease takes a company domain, a job posting and your résumé, and writes one
`.eml` draft for each contact you pick. You open the drafts in your mail client,
edit them and send them yourself. grease sends nothing, never touches your
inbox and needs no OAuth.

It is a portfolio rebuild of a "DM the boss" cold-outreach service, written to
show a particular design: a language model does two narrow jobs, and ordinary
code does everything else.

## Quick start

You need Go (the version in `go.mod`) and a llama.cpp server. With Docker:

```
docker run -p 127.0.0.1:8080:8080 -v ~/.cache/llama.cpp:/models -e LLAMA_CACHE=/models \
  ghcr.io/ggml-org/llama.cpp:server \
  -hf Qwen/Qwen2.5-7B-Instruct-GGUF:Q4_K_M --host 0.0.0.0 --port 8080
```

The first start downloads about 4.7 GB. Then, in another terminal:

```
go build -o grease ./cmd/grease
./grease -mock \
  -domain acme.com \
  -jd "https://boards.example.com/acme/senior-platform-engineer" \
  -resume ./jane-cv.pdf \
  -name "Jane Doe" \
  -from jane@example.com
```

Replace the `-jd` URL with a real posting, or paste the text. `-mock` uses
made-up contacts, so you can try grease without a Hunter account. For real
contacts, export `HUNTER_API_KEY` and drop `-mock`.

## How it works

```
posting (text or URL) ──fetch, strip HTML──▶ text
text                  ──model, with grammar──▶ role, company, tech stack, seniority, department
domain                ──Hunter | CSV | mock──▶ contacts
contacts              ──group by department──▶ you choose
each choice           ──model──▶ email body
body + résumé         ──MIME──▶ .eml file
```

### Where the model is used

**Reading the posting.** Job postings have no common format, so parsing them by
hand would be endless work. The model returns JSON restricted by a GBNF grammar.
grease validates it and stops if it is unusable. The drafting step sees these
fields, not the posting itself.

**Writing the email body.** The model gets those fields, your résumé text and the
recipient's name and position. It writes the greeting, body and sign-off. Read
each draft before sending: the prompt tells the model not to invent experience,
but nothing enforces that.

The recipient, subject line, MIME structure and attachment are built by code.

### What the model does not decide

- **The company domain.** You supply it. A wrong guess would spend Hunter
  credits on the wrong company.
- **Who to contact.** Contacts whose department matches the role are listed
  first and the rest below them. There is no scoring, and you choose.
- **Whether to try again.** grease never retries a failed model or API call.
  Repeated retries against a rate limit can get an API key suspended, and
  feeding a model its own bad output tends not to help.

## Contacts

By default grease calls Hunter's Domain Search with your own key, read from
`HUNTER_API_KEY` and never stored. It does not scrape anything.

One run covers one domain and makes one query. `-limit` above 100 adds pages,
and `-dept-search` adds a query for the role's department. If a later query
fails, you see the results already fetched.

Hunter results are saved under your user cache directory (`~/.cache/grease` on
Linux) and reused for `-cache-ttl`. They contain people's contact details, so
only your user can read them. Expired entries are deleted on the next lookup
that uses the cache. Delete the directory to remove them sooner.

To use your own list instead, pass `-contacts` a CSV file. The header row must
include `email`; `first_name`, `last_name`, `position`, `seniority` and
`department` are optional.

```
email,first_name,last_name,position,department
ada@acme.com,Ada,Lovelace,VP of Engineering,it
```

## Résumé formats

The file given to `-resume` is attached unchanged. To draft the email, grease
also needs its text:

- Plain text and Markdown are read directly.
- PDFs are read with `pdftotext`, which you must install (`poppler-utils` on
  Debian and Ubuntu, `poppler` with Homebrew).
- For `.docx` files and scanned PDFs, pass a text version with `-resume-text`.
  There is no OCR.

You can also use `-resume-text` to correct a poor PDF extraction.

## Flags

| Flag | Meaning |
|------|---------|
| `-domain` | Company domain, such as `acme.com` (required unless `-contacts` is given) |
| `-jd` | Job posting as text or an `http(s)` URL (required) |
| `-resume` | Résumé to attach (required) |
| `-resume-text` | Plain-text résumé to draft from |
| `-name` | Your name (required) |
| `-from` | Your email address (required) |
| `-out` | Output directory (default `./grease-out`) |
| `-llm` | llama.cpp server URL (default `http://localhost:8080`) |
| `-contacts` | CSV of contacts, used instead of Hunter |
| `-mock` | Use made-up contacts instead of Hunter |
| `-limit` | Most contacts to fetch (default 10, maximum 500; Hunter's Free plan allows 10) |
| `-dept-search` | Also search the role's department and list those first; may use credits |
| `-cache-ttl` | How long to reuse a Hunter lookup (default `168h`; `0` disables) |
| `-version` | Print version information |

Before doing any work, grease checks your address, the Hunter key or contacts
file, the résumé and the model server. Existing drafts are never overwritten.
If one draft fails, the others are still written and the exit status is non-zero.

## Model support

grease uses llama.cpp's native `/completion` endpoint, which accepts a raw
grammar. Prompts use the ChatML format, which Qwen2.5 expects. Other formats
need another implementation of `prompt.Template`, and other backends another
`llm.Completer`; neither is included. Reasoning models are a poor fit, because
their hidden tokens make an interactive tool slow.

## Code layout

```
cmd/grease/   flags, contact selection, wiring
internal/
  types/      shared types and the department list
  llm/        Completer interface and llama.cpp client
  prompt/     chat templates
  jd/         fetching postings and stripping HTML
  extract/    posting to structured fields, and the grammar
  enrich/     contact providers: Hunter, CSV, mock, cache
  filter/     grouping by department
  draft/      email body and subject
  emit/       .eml assembly
  buildinfo/  version information
```

The extraction grammar is generated from the department list in
`internal/types`, so the two stay in step.

## Development

```
make check      # format, vet, go fix, tests, lint, vulnerability scan
go test ./...   # tests only; no model, network or Hunter key needed
```

The tests use fake servers. The PDF test is skipped if `pdftotext` is missing.
A fake server cannot tell whether llama.cpp accepts the grammar, so after
changing it, run the test against a real one:

```
GREASE_LLAMA_URL=http://127.0.0.1:8080 go test ./internal/extract/
```
