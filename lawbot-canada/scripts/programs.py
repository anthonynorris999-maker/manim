#!/usr/bin/env python3
"""Turns the government's list of business programs into content/programs.json.

    scripts/programs.py LIST.xlsx --released 2025-07-17

LIST.xlsx is the newest "IC Programs and Services" file of the Business Benefits
Finder dataset on open.canada.ca (Open Government Licence - Canada). The file has
no columns for the kind of help, the place or the owner a program is meant for,
so those come from the words of each entry. Entries in content/programs-checked.json
were read on the official page by hand: they come first and replace a listed
program of the same name. content/programs-labels.json holds labels corrected
by reading each entry; they win over the guesses made here.
"""
import argparse, collections, json, os, re
import openpyxl

ap = argparse.ArgumentParser()
ap.add_argument("list")
ap.add_argument("--released", required=True)
ap.add_argument("--report", action="store_true", help="print what the sorting did")
a = ap.parse_args()
here = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "content")

PLACES = {
    "ab": r"Alberta|Calgary|Edmonton|Lethbridge|Red Deer|Medicine Hat|Grande Prairie",
    "bc": r"British Columbia|\bB\.?C\.?\b|Vancouver|Victoria\b(?! Fund)|Kelowna|Okanagan|Surrey|Kootenay|Fraser Valley|Nanaimo",
    "mb": r"Manitoba|Winnipeg|Brandon\b",
    "nb": r"New Brunswick|Nouveau-Brunswick|Moncton|Fredericton|Saint John\b",
    "nl": r"Newfoundland|Labrador|St\. John['’]s",
    "ns": r"Nova Scotia|Halifax|Cape Breton",
    "nt": r"Northwest Territories|\bN\.?W\.?T\.?\b|Yellowknife|Inuvialuit",
    "nu": r"Nunavut|Kakivak|Kivalliq|Kitikmeot|Baffin|Iqaluit",
    "on": r"Ontario|Toronto|Ottawa|Hamilton|Mississauga|Waterloo|Kitchener|Niagara|Windsor|Sudbury|Thunder Bay|Peel\b|Durham Region|York Region|Brampton|Kingston",
    "pe": r"Prince Edward Island|\bP\.?E\.?I\.?\b|Charlottetown",
    "qc": r"Qu[eé]bec|Montr[eé]al|Laval\b|Gatineau|Sherbrooke|Longueuil|Nunavik",
    "sk": r"Saskatchewan|Saskatoon|Regina\b",
    "yt": r"Yukon|Whitehorse",
}
REGIONS = {
    r"\bAtlantic\b(?! (?:salmon|cod|Ocean))|\bACOA\b|\bCBDC\b|Community Business Development Corporation": ["nb", "nl", "ns", "pe"],
    r"Maritimes?\b(?! (?:sector|industr|transport|vessel|security))": ["nb", "ns", "pe"],
    r"PrairiesCan|Prairies Economic Development|\bPrairie(?:s| provinces)\b": ["ab", "mb", "sk"],
    r"Western Canad|Western Economic Diversification": ["ab", "bc", "mb", "sk"],
    r"PacifiCan|Pacific Economic Development": ["bc"],
    r"CanNor|Canadian Northern Economic Development|the (?:three )?territories": ["nt", "nu", "yt"],
    r"FedDev|FedNor": ["on"],
    r"for Quebec Regions": ["qc"],
    r"Joint Economic Development Initiative": ["nb"],
}
OWNERS = {
    "black": r"\bBlack\b(?![- ](?:Sea|Diamond|Lake|spruce))|African[- ](?:Canadian|Nova Scotian|descent)",
    "indigenous": r"Indigenous|First Nations?|Inuit|M[eé]tis|Aboriginal|Inuvialuit|Cree\b|Mi['’]kma",
    "women": r"\bwom[ae]n\b|female[- ]",
    "youth": r"\byouth\b|young (?:entrepreneur|people|adult|farmer|business|professional|owner)|aged? (?:18|19) to|(?:18|19) (?:to|and|-|–) ?(?:29|30|34|35|39)",
    "newcomer": r"newcomer|immigrant (?:entrepreneur|business|owner)|(?:new|recent) immigrants?|immigrants",
    "disability": r"disabilit",
    "veteran": r"\bveterans?\b|military (?:member|spouse|famil)",
    "lgbtq": r"LGBT",
    "language": r"official[- ]language minorit|francophone|Acadian|English[- ]speaking (?:communit|entrepreneur|Quebec)",
}
KINDS = {
    "tax": r"tax (?:credit|incentive|rebate|exempt|deduction|deferral|reduction|holiday|relief|refund|break)|refundable credit|property tax",
    "loan": r"\bloans?\b|\blend(?:s|ing|er)?\b|micro-?(?:loan|credit)|line of credit|repayable (?:contribution|fund|financ)|\bfinancing\b",
    "wage": r"wage subsid|hir(?:e|ing) (?:a |an )?(?:student|graduate|intern|youth|apprentice|worker|employee|recent|summer|post)|subsid\w+ (?:to hire|wages)|internship|cost of (?:hiring|training|wages)|salary (?:cost|subsid)|training (?:costs|grant)",
    "grant": r"\bgrants?\b|\bfund(?:s|ing|ed)?\b|\bcontributions?\b|\brebates?\b|\bsubsid(?:y|ies|ized)\b|financial (?:support|assistance|aid|help|incentive)|cost[- ]shar|\bcover(?:s|ing)? (?:up to|part of)|receive up to|get up to|\bbursar|\bawards?\b|up to (?:\$|\d+ ?%)",
}
clean = lambda s: re.sub(r"\s+", " ", str(s or "").replace("\xa0", " ").replace("​", "")).strip()
key = lambda s: re.sub(r"[^a-z0-9]+", "", s.lower())


def web(*urls):
    for u in map(clean, urls):
        if re.match(r"https?://[^\s/]+\.[^\s]+$", u):
            return u
    return ""


FINDER = "https://ised-isde.canada.ca/site/innovation-canada/en"
rows = list(openpyxl.load_workbook(a.list, read_only=True).worksheets[0].values)[2:]
with open(f"{here}/programs-checked.json", encoding="utf-8") as f:
    checked = json.load(f)
taken = {key(n) for p in checked["programs"] for n in [p["name"], *p.pop("replaces", [])]}
out, seen, nolink = [], set(), 0
for r in rows:
    name, short, long, org = clean(r[0]), clean(r[2]), clean(r[4]), clean(r[6])
    if not name or not (short or long):
        continue
    url = web(r[8], r[9])
    k = (key(name), key(org))
    if k in seen or key(name) in taken:
        continue
    seen.add(k)
    text = " ".join([name, short, long])
    # The place: who runs it says most, then the program's own words.
    where = set()
    federal = org.startswith("Government of Canada") and ";" not in org
    for source in ([name + " " + short + " " + long] if federal else [org, name + " " + short, long]):
        for c, p in PLACES.items():
            if re.search(p, source):
                where.add(c)
        for p, cs in REGIONS.items():
            if re.search(p, source) or (federal and re.search(p, org)):
                where.update(cs)
        if where:
            break
    kinds = [x for x, p in KINDS.items() if re.search(p, text, re.I)]
    # "Funding" beside a loan or a tax credit usually means that loan or credit.
    if "grant" in kinds and ("loan" in kinds or "tax" in kinds) and not re.search(r"\bgrants?\b|non-?repayable|\brebates?\b|\bcontributions?\b|subsid", re.sub(r"(?i)(?<!non-)(?<!non)repayable contributions?", "", text), re.I):
        kinds.remove("grant")
    owners = [x for x, p in OWNERS.items() if re.search(p, text + " " + org, 0 if x in ("black", "indigenous", "language") else re.I)]
    out.append({"name": name, "org": re.sub(r"^Government of Canada, ", "", org), "where": sorted(where),
                "kinds": kinds or ["advice"], "for": owners, "what": long or short, **({"national": True} if not where and (federal or org.startswith(("Canada Council", "Telefilm Canada", "Futurpreneur"))) else {}), "url": url or FINDER, **({} if url else {"nolink": True})})
    nolink += not url
out.sort(key=lambda p: p["name"].lower())
with open(f"{here}/programs-labels.json", encoding="utf-8") as f:
    labels = json.load(f)
for p in out:
    if fix := labels.get(p["name"] + " | " + p["org"]):
        p.pop("national", None)
        p.update({k: v for k, v in fix.items() if v or k != "national"})
data = {**{k: v for k, v in checked.items() if k != "programs"}, "released": a.released, "programs": checked["programs"] + out}
with open(f"{here}/programs.json", "w", encoding="utf-8") as f:
    json.dump(data, f, ensure_ascii=False, separators=(",", ":"))
print(len(rows), "listed,", len(out), "kept,", len(checked["programs"]), "checked by hand,", nolink, "without a link")
if a.report:
    for f in ("kinds", "for", "where"):
        print(f, collections.Counter(x for p in out for x in (p[f] or ["-"])).most_common())
