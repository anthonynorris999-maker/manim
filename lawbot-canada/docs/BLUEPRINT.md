# LawBot Canada: blueprint

A desktop reference library of Canadian law that works offline. One Windows
`.exe` plus one database file. Everything is browsable, searchable, summarised
and editable without asking an AI anything.

## Who it is for

One person who wants the whole of Canadian federal law on their own PC, with
deep researched sections for **automotive**, **insurance** and **business**. They
are not a lawyer. They want to click, scroll, search and get an answer with the
exact section of law behind it.

## Rules every part follows

1. **Never invent law.** Every legal statement is backed by a cite. A local cite
   points at a section we hold; a web cite points at an official page that was
   actually read, with the date it was read.
2. **Say what kind of text it is.** Official text, Parliament's own summary,
   written summary and auto summary are always labelled as such.
3. **User edits never touch official text.** They live in a separate file and
   survive every update.
4. Plain words, short sentences, sentence case, Canadian spelling. No em dashes.
5. This is legal information, not legal advice. Say it once, quietly.

## Layout of the project

    main.go                 command line: (no args) run app | build | serve | export
    internal/store          schema.go, types.go (shared contract), law queries, personal data
    internal/ingest         official XML -> law database
    internal/bills          LEGISinfo JSON -> bills
    internal/server         HTTP API + embedded interface
    internal/update         downloads new official data and rebuilds
    internal/desktop        opens the app window, single instance, shortcuts
    web/                    the interface (plain HTML, CSS, JS modules, no build step)
    content/                researched JSON, embedded in the exe
    scripts/                cross-compile and packaging

Official data on this machine (read only):
`/workspace/justicecanada/laws-lois-xml` (Justice Canada, Open Government Licence).

## Document ids

| kind | id | source file |
|---|---|---|
| act | `act:I-11.8` | `eng/acts/I-11.8.xml` |
| reg | `reg:SOR-2001-102`, `reg:C.R.C.,_c._1038` | `eng/regulations/<name>.xml` |
| enacted | `enacted:2024-c10` | `annual-statutes-lois-annuelles/en/2024/2024-c10_E.xml` (suffix `_E`/`_e` removed) |
| bill | `bill:44-1-C-288` | LEGISinfo |
| prov | `prov:on-90i08` | provincial sources |

A `target` (for notes, stars, filing, edits) is a doc id, a doc id plus
`#<section label>`, a question id `q:auto-001`, or a guide block `g:automotive/<chapter id>`.

## Section HTML

Each row's `html` is the body only. Its number, marginal note and history are
separate columns. All text is escaped. Only these elements and classes:

    <div class="pv l1|l2|l3|l4|l5|l6"><span class="lb">(1)</span><div class="bd">...</div></div>
        subsection=l1 paragraph=l2 subparagraph=l3 clause=l4 subclause=l5 subsubclause=l6
    <p>                       text
    <p class="ct">            text continued after a list (Continued* elements)
    <h5 class="mn">           marginal note on a subsection
    <h4 class="gh">           heading inside a schedule
    <div class="df"><dfn>term</dfn> ... <i lang="fr">terme</i></div>   definition
    <div class="fm"> with <div class="fx">formula text</div> and <dl class="fd"><dt>A</dt><dd>..</dd></dl>
    <div class="tw"><table>..</table></div>  tables, with colspan/rowspan from CALS spans
    <a class="x" data-doc="act:C-46" data-sec="320.14">..</a>   link to a document we hold
    <a class="xi" data-sec="10">..</a>       link to a section of the same document
    <cite>                    a title we do not hold
    <span class="rp">[Repealed, ...]</span>
    <span class="nif">        text not yet in force
    <aside class="fn">        footnote
    <figure class="im">       image we do not hold: its alternate text
    <sup> <sub> <b> <i> <br> <ul class="ls"> <li>

## Content files (written by the research team)

### `content/guides/<topic>.json`

```json
{
  "topic": "automotive",
  "title": "Automotive",
  "tagline": "One plain sentence on what this section covers.",
  "reviewed": "2026-12-25",
  "overview": "Two to four short paragraphs, separated by blank lines.",
  "keyFacts": [ { "value": "$1 million", "label": "Maximum fine ...", "detail": "one sentence", "cites": [] } ],
  "chapters": [
    { "id": "vehicle-safety", "title": "Vehicle safety standards", "summary": "One sentence.",
      "body": "Markdown: short paragraphs, **bold**, bullet lists only. No headings, no tables, no HTML.",
      "points": [ { "text": "One fact.", "cites": [] } ],
      "cites": [] }
  ],
  "regulators": [ { "name": "Transport Canada", "role": "What it does here.", "url": "https://..." } ],
  "checklists": [ { "id": "buy-used", "title": "Buying a used car", "intro": "", "items": [ { "text": "", "cites": [] } ] } ],
  "penalties": [ { "what": "The offence in plain words", "max": "The maximum", "cites": [] } ],
  "deadlines": [ { "what": "", "when": "", "cites": [] } ],
  "glossary": [ { "term": "", "meaning": "", "cites": [] } ],
  "changes": [ { "date": "2026-07-01", "title": "", "status": "in force | passed, not in force | proposed", "detail": "", "cites": [] } ]
}
```

### `content/questions/<topic>.json`

```json
[ { "id": "auto-001", "topic": "automotive", "group": "Buying and selling",
    "q": "A question the way a person would type it?",
    "a": "The direct answer in one to three sentences.",
    "more": "Markdown with the detail, limits and exceptions.",
    "where": "Canada",
    "tags": ["recall", "defect"],
    "cites": [] } ]
```

### Cites

    {"doc":"act:M-10.01","section":"10(1)","label":"Motor Vehicle Safety Act, s. 10(1)"}
    {"url":"https://www.ontario.ca/laws/statute/90i08","label":"Insurance Act (Ontario), s. 251","checked":"2026-12-25"}

Local cites are checked by a script at build time: the document and the section
must exist, and must not be repealed unless `"historical": true`.

### `content/topics/<topic>.json`

    [ { "doc": "act:M-10.01", "tier": "core", "group": "Vehicle safety", "why": "Sets the safety standards every vehicle sold must meet.", "aka": ["MVSA"] } ]

`aka` is optional: common names and short forms people actually type (CASL, PIPEDA, CBCA). They are searchable and shown under the title.

### `content/summaries/<batch>.json`

    { "act:M-10.01": { "plain": "...", "who": "...", "points": ["...", "..."] } }

### `content/timeline.json`, `content/provinces.json`

See the brief given to their authors; both are lists of plain objects with cites.

## HTTP API (all JSON, 127.0.0.1 only)

Errors: status 4xx/5xx with `{"error":"plain sentence"}`. Lists are `[]`, never null.

| Method and path | Returns |
|---|---|
| GET `/api/ping` | `{"app":"lawbot-canada","version":""}` |
| GET `/api/status` | `{version, ready, data:{lawsCurrentTo, billsCurrentTo, builtAt, sourceCommit, counts:{act,reg,enacted,bill,prov,sections,terms,questions}}, job:Job}` |
| GET `/api/dashboard` | see below |
| GET `/api/docs?kind=act,reg&topic=&tier=&status=&letter=&from=&to=&q=&parl=&sort=title&page=1&per=60` | `{total,page,per,items:[DocCard],letters:{"A":12,...}}`; sort: `title newest oldest amended longest` |
| GET `/api/doc?id=` | `{doc:DocCard+{minister,currentTo,sourceUrl,officialSummary,extra}, toc:[TocItem], summary:Summary, enabling:[DocRef], regs:[DocRef], amendedBy:[DocRef], amends:[DocRef], enacts:[DocRef], bill:DocRef or null, recent:[{citation,date,doc:DocRef or null}], topics:[{topic,tier,group,why}], user:UserLayer}` |
| GET `/api/sections?doc=&from=0&n=40` | `{total, items:[SectionRow]}` |
| GET `/api/resolve?doc=&section=10(1)` | `{ord, anchor}` or 404 |
| GET `/api/history?doc=` | `{items:[{label,note}]}` |
| GET `/api/search?q=&kind=&topic=&status=&doc=&page=1&per=20` | `{total, tookMs, titles:[DocCard], items:[Hit], facets:{kind:{},topic:{}}}` |
| GET `/api/suggest?q=` | `{docs:[DocRef], questions:[{id,topic,q}], terms:[{term,count}]}` fast, at most 6 each |
| GET `/api/ask?q=` | `{questions:[Question], terms:[Term], items:[Hit]}` |
| GET `/api/terms?q=&page=&per=` | `{total, items:[{term,text,label,doc:DocRef}]}` |
| GET `/api/guide?topic=` | the guide JSON plus `docs:{core:n,related:n}`, `questions:n`, `user` |
| GET `/api/questions?topic=&group=&q=&page=&per=` | `{total, groups:[{group,n}], items:[Question]}` user's own questions included, `mine:true` |
| GET `/api/timeline`, `/api/provinces` | the content JSON |

`/api/dashboard`:

    { counts:{act:{total,in_force,repealed},reg:{...},enacted:{total},bill:{total,law,active,died}},
      topics:[{topic,docs,questions}], passedPerYear:[{year,n}], amendedPerYear:[{year,acts,regs}],
      recent:[{doc:DocRef,date,citation,by:DocRef|null}] (40), oldest:[{doc,year}] (8), longest:[{doc,words}] (8),
      mostAmended:[{doc,n}] (8), billsLatest:[DocCard] (10), billsByStage:[{stage,n}],
      byDecade:[{decade,n}]   (in-force Acts by the decade they were first enacted),
      shelf:[{id,title,words,year,topic}]   (EVERY in-force Act in sort_title order; topic = automotive|insurance|business when the Act is core to one, else "") }

The importer precomputes all of it under content key `stats`; the server returns it with live `questions` counts and `me`-dependent parts added.

Personal data (all in `mydata.db`):

| Method and path | Body or query |
|---|---|
| GET `/api/me` | `{folders:[{id,name,color,n}], stars:[Saved], notes:[{target,title,sub,body,updated}], recent:[Saved], entries:[Entry], settings:{}}` |
| PUT `/api/star` | `{target,title,sub,on}` |
| PUT `/api/note` | `{target,title,sub,body}`; empty body deletes |
| POST/PUT/DELETE `/api/folder` | `{name,color}` / `{id,name,color}` / `?id=` |
| GET `/api/folder?id=` | `{id,name,color,items:[Saved]}` |
| PUT/DELETE `/api/file` | `{folder,target,title,sub}` / `?folder=&target=` |
| PUT/DELETE `/api/edit` | `{target,field,value}` / `?target=&field=`; field e.g. `summary.plain`, `body`, `a` |
| POST/PUT/DELETE `/api/entry` | the user's own entries: `{id?,type:"question"|"note"|"law",topic,title,body,link}` |
| PUT `/api/setting` | `{key,value}` |
| PUT `/api/seen` | `{target,title,sub}` recently viewed |
| GET `/api/backup`, POST `/api/restore` | the whole personal file as JSON |

`Saved = {target,title,sub,at}`. `UserLayer = {starred, note, edits:{field:value}, folders:[id]}`.

App control: POST `/api/update {"what":"laws"|"bills"|"all"}`; GET `/api/job`
`{state:"idle|running|done|error", step, detail, pct, error, newVersion}`; GET `/api/live` (event
stream that keeps the app alive while a window is open and pushes job progress);
POST `/api/quit`; POST `/api/shortcut` (desktop shortcut).

Security: bind to 127.0.0.1 only; reject requests whose Host is not
127.0.0.1/localhost; reject writes whose Origin is present and not our own.
