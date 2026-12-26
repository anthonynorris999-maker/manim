"""Cuts the library into compressed pieces and finishes the pages of the phone version."""
import base64, hashlib, json, os, re, shutil, sqlite3, sys, zlib
from concurrent.futures import ThreadPoolExecutor

db, out, engine, sq = sys.argv[1:]
PIECE = int(os.environ.get("PIECE", 1 << 20))


def pack(b):
    c = zlib.compressobj(9, zlib.DEFLATED, -15)
    return c.compress(b) + c.flush()


shutil.copy(sq, f"{out}/js/sqlite3.wasm")

# A fresh copy puts each table in one stretch, so one piece holds neighbours.
tidy = os.path.join(os.path.dirname(engine), "tidy.db")
# KEEP=1 leaves a library that was tidied before as it is: after a small change
# most pieces then stay the same and need not be uploaded again.
if os.environ.get("KEEP"):
    shutil.copy(db, tidy)
else:
    con = sqlite3.connect(db)
    con.execute("VACUUM INTO ?", (tidy,))
    con.close()
os.makedirs(f"{out}/data")
with open(engine, "rb") as f, open(f"{out}/data/engine.txt", "wb") as g:
    g.write(base64.b64encode(pack(f.read())))
size = os.path.getsize(tidy)


def cut(n):
    with open(tidy, "rb") as f:
        f.seek(n * PIECE)
        b = pack(f.read(PIECE))
    with open(f"{out}/data/{n:04d}.txt", "wb") as g:
        g.write(base64.b64encode(b))


with ThreadPoolExecutor() as pool:
    list(pool.map(cut, range((size + PIECE - 1) // PIECE)))
with open(f"{out}/data/info.json", "w") as f:
    with open(engine, "rb") as e, open(tidy, "rb") as t:
        mark = hashlib.sha256(hashlib.file_digest(e, "sha256").digest() + hashlib.file_digest(t, "sha256").digest()).hexdigest()[:16]
    json.dump({"id": mark, "size": size, "piece": PIECE, "first": []}, f)

p = f"{out}/index.html"
s = open(p, encoding="utf-8").read()
s = re.sub(r'<link rel="manifest".*?\n|<meta (?:property|name)="(?:og|twitter):.*?\n', "", s)
s = s.replace("<title>LawBot Canada</title>", '<title>LawBot Canada</title>\n<meta name="claude:search" content="A pocket library of Canadian federal law: every Act and regulation in force, bills since 1994, and plain-language summaries. Search in everyday words, read a law with its summary beside it, and browse full rundowns on cars, insurance and business, with 1,600 government grants, loans and tax credits. Keep notes, stars and folders. Dark green with cream text and drawn car, umbrella and shop cards.">')
s = s.replace(", viewport-fit=cover", "")  # keeps the header clear of a phone's notch
s = s.replace("Every federal law of Canada on your own computer,", "Every federal law of Canada on your phone,").replace(" Works offline.", "")
s = s.replace('href="css/pages.css">', 'href="css/pages.css">\n<link rel="stylesheet" href="css/phone.css">')
open(p, "w", encoding="utf-8").write(s)
