package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// everydayQueries are things people type, the sections that answer them (any
// one will do) and the ready-made question that does. "-" means that nothing
// should be claimed, "?" that nobody has judged it.
const everydayQueries = `theft over 5000 | C-46:334 C-46:322 | -
cruelty to animals | C-46:445.1 C-46:446 | -
how long is a parental leave | L-2:206.1 E-5.6:23 | -
can a debt collector call me at work | B-1.01:627.37 | -
caught shoplifting what happens | C-46:334 C-46:322 | -
someone punched me at a bar | C-46:266 C-46:265 C-46:267 | -
penalty for drunk driving first time | C-46:320.19 C-46:320.14 | auto-039
i refused to blow into the breathalyzer | C-46:320.15 | auto-040
my ex keeps stalking me | C-46:264 | -
someone threatened to kill me | C-46:264.1 | -
he posted my nudes online | C-46:162.1 | -
is it legal to record a phone call in canada | C-46:184 | -
can i use force to defend myself | C-46:34 | -
what is the age of consent in canada | C-46:150.1 | -
is it illegal to carry a knife | C-46:90 C-46:88 | -
do i need a licence to buy a gun | F-11.6:5 F-11.6:7 C-46:91 F-11.6:23 | -
how do i get a pardon | C-47:4 C-47:3 C-47:4.1 | -
what is the sentence for murder in canada | C-46:235 C-46:745 | -
break and enter sentence | C-46:348 | -
my car was stolen | C-46:333.1 | auto-046
how much weed can i have | C-24.5:8 | auto-041
how much weed can i carry in public | C-24.5:8 | -
selling cocaine jail time | C-38.8:5 | -
can teenagers go to jail | Y-1.5:39 Y-1.5:42 Y-1.5:38 Y-1.5:3 | -
can i be fired for no reason | L-2:240 L-2:230 | biz-040 biz-039
how much severance pay do i get | L-2:235 L-2:230 | biz-039
do i get paid overtime after 40 hours | L-2:174 L-2:169 | -
how many vacation days am i entitled to | L-2:184 L-2:184.01 L-2:185 | -
how many sick days do i get | L-2:239 | biz-042
time off when a family member dies | L-2:210 | -
refuse to do dangerous work | L-2:128 | -
can i collect ei if i quit | E-5.6:30 E-5.6:29 | ins-078
how long can i be on maternity leave | L-2:206 E-5.6:22 E-5.6:12 L-2:206.2 | -
my boss is harassing me | L-2:125 H-6:14 | -
my employer discriminates against me because of my race | H-6:7 H-6:3 | -
pay men and women the same | H-6:11 P-4.2:2 | -
how do i get divorced | D-3.4:8 | -
how much child support do i have to pay | D-3.4:15.1 SOR-97-175:3 SOR-97-175:1 | -
who gets custody of the kids | D-3.4:16 D-3.4:16.1 | -
do i have to pay alimony | D-3.4:15.2 | -
can gay couples get married | C-31.5:2 C-31.5:4 | -
how do i become a canadian citizen | C-29:5 C-29:3 | -
can i lose my permanent residence | I-2.5:46 I-2.5:28 | -
how do i claim refugee status | I-2.5:96 I-2.5:99 I-2.5:97 | -
can i be deported for a crime | I-2.5:36 I-2.5:44 I-2.5:48 | -
my flight was cancelled do i get compensation | C-10.4:86.11 SOR-2019-150:19 SOR-2019-150:18 SOR-2019-150:12 | -
airline lost my bag | SOR-2019-150:23 C-10.4:86.11 | -
file my taxes late penalty | I-3.3:162 | biz-030
what happens if i dont file taxes | I-3.3:162 I-3.3:238 I-3.3:150 | biz-030
going to jail for tax evasion | I-3.3:239 | -
do i pay tax when i sell my house | I-3.3:40 I-3.3:38 | -
how long do i keep tax records | I-3.3:230 | biz-095
first home savings account | I-3.3:146.6 | -
how much can i put in my rrsp | I-3.3:146 I-3.3:147.1 | -
can i pay off my mortgage early | I-15:10 | -
credit card stolen who pays | B-1.01:627.33 | -
what is the highest legal interest rate | C-46:347 SOR-2024-114:2 SOR-2024-114:1 | auto-062 biz-056
is a pyramid scheme illegal | C-34:55.1 C-34:55 | -
store charged me more than the sticker price | C-34:54 C-34:74.05 | -
fake reviews | C-34:74.01 C-34:52 C-34:74.02 | biz-065
company leaked my personal information | P-8.6:10.1 | biz-071
stop getting spam emails | E-1.6:6 | biz-068
telemarketers keep calling me | T-3.4:41 C-34:52.1 T-3.4:41.1 | -
how long does copyright last | C-42:6 | -
can i use a song in my youtube video | C-42:29 C-42:29.21 C-42:27 | -
someone stole my logo | T-13:20 T-13:19 T-13:7 | biz-080
register a trademark | T-13:30 | -
patent my idea | P-4:27 P-4:28.2 P-4:28.3 | biz-077
declare personal bankruptcy | B-3:49 | biz-103
will bankruptcy wipe out my student loans | B-3:178 | -
incorporate my business | C-44:5 C-44:6 C-44:8 | biz-002 biz-003
are directors personally liable for unpaid wages | C-44:119 C-7.75:81 | biz-015
do i have to serve on a jury | C-46:626 C-46:638 C-46:632 | -
police searched my car without a warrant | CONST-1982:8 C-46:487.11 C-46:489 | -
do i have to talk to the police when arrested | CONST-1982:10 CONST-1982:7 CONST-1982:11 | -
right to a lawyer | CONST-1982:10 | -
freedom of speech | CONST-1982:2 | -
freedom of religion | CONST-1982:2 | -
innocent until proven guilty | CONST-1982:11 C-46:6 | -
trial taking too long | CONST-1982:11 | -
cruel and unusual punishment | CONST-1982:12 | -
notwithstanding clause | CONST-1982:33 | -
who is allowed to vote | E-2.01:3 CONST-1982:3 E-2.01:6 | -
can i pay with cash legal tender | C-52:8 | -
hate speech laws | C-46:319 | -
is assisted suicide legal | C-46:241.2 C-46:241 C-46:227 | -
sell a car with a rolled back odometer | W-6:27 W-6:26 | auto-017
hit and run parked car | C-46:320.16 | auto-044
running from the cops in a car | C-46:320.17 | -
is prostitution legal in canada | C-46:286.1 C-46:286.2 C-46:286.4 | -
can i run a raffle | C-46:207 C-46:206 | -
someone used my name to open a credit card | C-46:402.2 C-46:403 | -
someone hacked my account | C-46:342.1 | -
is spanking my kid legal | C-46:43 | -
can i burn canadian money | C-52:11 C-46:456 | -
melting down pennies | C-52:11 | -
impersonating a police officer | C-46:130 | -
false police report | C-46:140 | ins-060
my neighbour's dog was poisoned | C-46:445 C-46:445.1 | -
dog fighting | C-46:447 C-46:445.1 | -
marrying two people at once | C-46:290 | -
forced marriage | C-46:293.1 | -
can i marry my cousin | M-2.1:2 M-2.1:3 | -
parent took the kids and won't bring them back | C-46:282 C-46:283 C-46:281 | -
moving away with my child after divorce | D-3.4:16.9 D-3.4:16.91 D-3.4:16.92 D-3.4:16.93 | -
grandparents visiting rights | D-3.4:16.5 | -
change my child support amount | D-3.4:17 | -
does divorce end if we live apart one year | D-3.4:8 | -
leaving a baby in a hot car | C-46:218 C-46:215 | -
not feeding your kids | C-46:215 | -
pointing a gun at someone | C-46:87 | -
found a gun in the attic | C-46:105 F-11.6:88 | -
storing guns at home | SOR-98-209:5 SOR-98-209:6 SOR-98-209:7 C-46:86 | -
stealing mail | C-46:356 C-10:48 | -
opening someone elses mail | C-10:48 C-46:356 | -
stealing cable or internet | C-46:326 C-46:327 | -
dine and dash | C-46:364 | -
borrowing a car without permission | C-46:335 | -
owning burglary tools | C-46:351 | -
making a false fire alarm | C-46:437 | -
calling in a bomb threat | C-46:83.231 C-46:372 C-46:264.1 | -
harassing phone calls | C-46:372 C-46:264 | -
public nudity | C-46:174 C-46:173 | -
flashing someone | C-46:173 | -
drunk and disorderly in public | C-46:175 | -
starting a riot | C-46:64 C-46:63 C-46:65 | -
insider trading | C-46:382.1 C-44:131 | -
passing a bad cheque | C-46:362 C-46:364 | biz-048
escaping from prison | C-46:145 C-46:144 | -
skipping my court date | C-46:145 | -
breaking bail conditions | C-46:145 C-46:524 | -
breaking probation | C-46:733.1 | -
helping someone hide from police after a crime | C-46:23 | -
attempted crime punishment | C-46:463 C-46:24 | -
conspiracy to commit a crime | C-46:465 | -
joining a gang | C-46:467.11 C-46:467.111 | -
is ignorance of the law an excuse | C-46:19 | -
can a ten year old be charged with a crime | C-46:13 | -
criminal charges against a company | C-46:22.1 C-46:22.2 | biz-093
victim impact statement | C-46:722 | -
dangerous offender | C-46:753 C-46:752.1 | -
peace bond | C-46:810 | -
sex offender registry | C-46:490.012 H-3.7:4 S-8.7:4 | -
giving dna to police | C-46:487.05 C-46:487.051 C-46:487.04 | -
fingerprints taken by police | I-1:2 | -
appeal a conviction | C-46:675 C-46:813 | -
conversion therapy | C-46:320.102 C-46:320.101 | -
libel | C-46:298 C-46:301 C-46:300 | -
filming a movie in the theatre | C-46:432 | -
drone near an airport | SOR-96-433:901.47 A-2:4.9 | -
smoking on a plane | N-23.6:3 N-23.6:4 | -
unruly passenger on a flight | SOR-96-433:602.05 A-2:7.41 | -
overbooked flight bumped | SOR-2019-150:20 SOR-2019-150:15 SOR-2019-150:16 SOR-2019-150:17 | -
stuck on the tarmac | SOR-2019-150:8 SOR-2019-150:9 | -
seat next to my child on a plane | SOR-2019-150:22 | -
crossing the border with more than 10000 cash | P-24.501:12 SOR-2002-412:2 | -
lying to the border agent | C-52.6:153 C-52.6:13 I-2.5:16 I-2.5:127 | -
bringing alcohol back from the states | C-54.011:83 I-3:3 | -
can border agents search my phone | C-52.6:99 C-52.6:99.3 | -
cancel my passport | SI-81-86:9 SI-81-86:10 SI-81-86:10.1 SI-81-86:11 | -
passport for my child | SI-81-86:7 SI-81-86:8 | -
sponsor my parents to come to canada | I-2.5:13 I-2.5:12 SOR-2002-227:130 SOR-2002-227:133 | -
work in canada without a work permit | I-2.5:30 I-2.5:124 SOR-2002-227:196 SOR-2002-227:200 | -
marriage of convenience immigration | SOR-2002-227:4 | -
lying on an immigration application | I-2.5:40 I-2.5:127 | -
health exam to immigrate | I-2.5:38 I-2.5:16 | -
stay in canada on humanitarian grounds | I-2.5:25 | -
overstayed my visa | I-2.5:29 I-2.5:47 I-2.5:41 SOR-2002-227:182 SOR-2002-227:183 | -
give up canadian citizenship | C-29:9 | -
oath of citizenship | C-29:24 | -
born abroad to canadian parents | C-29:3 | -
lunch break at work | L-2:169.1 | -
my employer won't pay me | L-2:251.01 L-2:247 L-2:251.1 L-2:246.1 | -
pay stub | L-2:254 | -
shift schedule notice | L-2:173.01 L-2:173.1 | -
working on christmas day pay | L-2:197 L-2:196 | -
time off to look after sick mother | L-2:206.3 E-5.6:23.1 L-2:206.4 E-5.6:23.3 | -
leave for victims of domestic violence | L-2:206.7 | -
flexible hours request | L-2:177.1 | -
breastfeeding at work | L-2:181.2 | -
unpaid interns | L-2:167 L-2:167.01 L-2:178 | -
employer clothing uniform deduction from pay | L-2:254.1 | -
forced to join a union | L-2:68 L-2:70 L-2:95 | -
mass layoff notice | L-2:212 | -
punished for reporting my boss | C-46:425.1 L-2:147 L-2:246.1 P-31.9:19 | -
how many weeks of ei can i get | E-5.6:12 | -
ei waiting period | E-5.6:13 | -
pay back ei money i wasnt supposed to get | E-5.6:43 E-5.6:44 E-5.6:52 E-5.6:46 | -
ei sickness benefits | E-5.6:21 E-5.6:12 | -
self employed ei | E-5.6:152.07 E-5.6:152.02 E-5.6:152.03 E-5.6:152.05 | ins-081
cpp disability | C-8:44 C-8:42 C-8:56 | -
cpp when my husband dies | C-8:58 C-8:44 C-8:57 C-8:44.1 | -
split cpp after divorce | C-8:55.1 C-8:55 | -
guaranteed income supplement | O-9:11 O-9:12 | -
how long do i have to live in canada to get old age pension | O-9:3 O-9:4 | -
moving expenses deduction | I-3.3:62 | -
medical expenses tax credit | I-3.3:118.2 | -
charitable donation tax credit | I-3.3:118.1 | -
child care expenses deduction | I-3.3:63 | -
canada child benefit | I-3.3:122.6 I-3.3:122.61 | -
disability tax credit | I-3.3:118.3 | -
disagree with my tax assessment | I-3.3:165 I-3.3:169 | -
cra garnish my wages | I-3.3:224 | -
interest on unpaid taxes | I-3.3:161 | -
gift to my spouse tax | I-3.3:73 I-3.3:74.1 I-3.3:74.2 | -
taxes when someone dies | I-3.3:70 | -
tax on foreign property over 100000 | I-3.3:233.3 | -
rental income depreciation | I-3.3:20 I-3.3:13 I-3.3:18 C.R.C.,_c._945:1100 | -
gst credit low income | I-3.3:122.5 | -
gst rebate new house | E-15:254 E-15:256 | -
can the bank freeze my cheque deposit | B-1.01:627.2 B-1.01:627.21 B-1.01:627.22 B-1.01:627.24 | -
bank refused to open an account | B-1.01:627.17 B-1.01:627.19 B-1.01:627.18 | -
bank sold me something i didn't agree to | B-1.01:627.08 B-1.01:627.09 B-1.01:627.04 | -
gift card expired | B-1.01:627.38 | -
credit card grace period and minimum payment | B-1.01:627.34 B-1.01:627.35 SOR-2021-181:72 | -
mortgage renewal notice | B-1.01:627.31 B-1.01:627.6 | -
interest on a loan with no rate written down | I-15:3 I-15:4 | -
what happens if my bank fails | C-3:14 C-3:7 | ins-072
foreigners buying houses in canada | P-25.2:4 P-25.2:6 | -
right to housing | N-11.2:4 | -
down payment mortgage insurance | N-11:8 SOR-2012-282:5 SOR-2012-281:5 | ins-069
stop creditors from calling after bankruptcy | B-3:69.3 B-3:69 B-3:69.2 B-3:69.1 | -
what can i keep if i go bankrupt | B-3:67 | biz-102
consumer proposal | B-3:66.13 B-3:66.12 | -
boss went bankrupt owes me wages | W-0.8:5 W-0.8:4 W-0.8:7 B-3:81.3 | biz-105
won a prize but have to pay | C-34:53 | -
contest rules | C-34:74.06 | biz-066
sale price that was never the regular price | C-34:74.01 | biz-061
made in canada label | C-34:74.01 C-34:52 C-38:7 | -
bilingual packaging | C.R.C.,_c._417:6 C-38:10 | biz-082
company refuses to sell to me | C-34:75 | -
dangerous toy recall | C-1.68:31 C-1.68:8 C-1.68:32 | -
food allergy labels | C.R.C.,_c._870:B.01.010.1 C.R.C.,_c._870:B.01.010.2 | -
best before date | C.R.C.,_c._870:B.01.007 | -
selling spoiled food | F-27:4 | -
prescription drugs from the usa | F-27:8 C.R.C.,_c._870:C.01.045 C.R.C.,_c._870:C.01.043 | -
natural health products licence | SOR-2003-196:4 SOR-2003-196:5 SOR-2003-196:27 | -
vape flavours for kids | T-11.5:8 T-11.5:30.46 T-11.5:30.48 T-11.5:30.1 | -
grow cannabis at home | C-24.5:12 | -
smoking weed in a national park | C-24.5:8 N-14.01:16 | -
human organ sale | - | -
paying a surrogate mother | A-13.4:6 | -
sperm donor payment | A-13.4:7 | -
ask a company for the information they have on me | P-8.6:8 P-8.6:9 | biz-074
report a company that misused my data | P-8.6:11 | -
security cameras at work | P-8.6:7 P-8.6:7.3 P-8.6:5 | biz-073
see my government file | P-21:12 | -
how to file an access to information request | A-1:6 A-1:4 A-1:11 | -
government spying on me | C-23:12 C-23:21 | -
service in french at a government office | O-3.01:22 O-3.01:24 O-3.01:21 | -
wheelchair access on trains | C-10.4:170 C-10.4:172 SOR-2019-244:5 | -
get off the do not call list | T-3.4:41.2 T-3.4:41 | -
unlock my cell phone | C-42:41.18 C-42:41.1 T-3.4:24 | -
cell phone cancellation fee | T-3.4:27.04 T-3.4:27.03 T-3.4:24 T-3.4:27.01 | -
time off work to vote | E-2.01:132 E-2.01:133 | -
id needed to vote | E-2.01:143 | -
voting twice | E-2.01:281.5 | -
election signs in my condo | E-2.01:322 | -
donate to a political party limit | E-2.01:367 | -
student loan repayment assistance | SOR-95-329:19 S-22.7:15 SOR-95-329:20 | -
fishing without a licence | F-14:7 F-14:78 | -
killing migratory birds | M-7.01:5 | -
feeding bears in a national park | SOR-78-830:5 | -
dumping garbage in a lake | F-14:36 C-15.31:125 | -
endangered species | S-15.3:32 S-15.3:33 | -
boat licence | SOR-99-53:3 SOR-99-53:2 C-10.15:202 | -
drunk boating | C-46:320.14 C-46:320.11 | -
life jackets on a boat | SOR-2010-91:204 SOR-2010-91:205 SOR-2010-91:207 | -
new tires standards | SOR-2013-198:3 SOR-2013-198:4 | -
child car seat rules | SOR-2010-90:201 SOR-2010-90:101 | -
truck driver hours limit | SOR-2005-313:12 SOR-2005-313:13 | auto-076
electric vehicle mandate | SOR-2010-201:30.1 SOR-2010-201:30.11 SOR-2010-201:30.12 | auto-034
is chinese ev tariff still on | SOR-2024-187:2 SOR-2024-187:3 | auto-033
hide money overseas laundering | C-46:462.31 | -
bribing a foreign official | C-45.2:3 | -
lobbying the government | L-12.4:5 L-12.4:7 | -
suing the government | C-50:3 | -
flag burning | - | -
national anthem words | N-2:2 N-2:3 | -
quarantine when sick arriving in canada | Q-1.1:15 Q-1.1:12 Q-1.1:26 | -
emergency powers | E-4.5:17 E-4.5:19 E-4.5:3 | -
indian status registration | I-5:6 I-5:5 | -
reserve land ownership | I-5:20 I-5:18 | -
tax exemption for status indians | I-5:87 | -
pension if i leave my job early | P-7.01:17 P-7.01:26 P-7.01:16 | -
copy a dvd i own | C-42:29.22 C-42:29.24 | -
photocopying a textbook for class | C-42:29.4 C-42:30.3 C-42:29 | -
who owns a photo my employee took | C-42:13 | biz-078
design of a product protection | I-9:3 I-9:5 I-9:11 I-9:7 | -
landlord wont return my deposit | - | -
speeding ticket points | - | -
write a will | - | -
neighbour's fence is on my property | - | -
adopt a child | - | -
minimum wage in ontario | - | biz-037
eviction notice | - | -
small claims court | - | -
name change after marriage | - | -
school vaccination rules | - | -
drug product labelling | C.R.C.,_c._870:C.01.004 C.R.C.,_c._870:C.01.003 C.R.C.,_c._870:C.01.005 F-27:9 | -
patent agent licence | C-33.7:26 C-33.7:33 C-33.7:27 | -
trademark agent | C-33.7:29 C-33.7:33 T-13:66 C-33.7:30 | -
custody of documents | - | -
strike vote | L-2:87.3 | -
sentencing judge parole eligibility murder | C-46:745 C-46:745.4 C-46:745.2 | -
hours of service exemption | SOR-2005-313:3 SOR-2005-313:2 | -
my ex keeps texting me after i told him to stop | C-46:264 C-46:372 | -
neighbour killed my cat | C-46:445 C-46:445.1 | -
guy stole my bike | C-46:334 C-46:322 | -
is it illegal to carry pepper spray | C-46:90 C-46:88 C-46:84 C-46:91 SOR-98-462:3 | -
can i record a phone call with my landlord | C-46:184 C-46:183.1 | -
someone hacked my facebook account | C-46:342.1 C-46:430 C-46:402.2 | -
fake id at a bar | C-46:368 C-46:366 C-46:403 C-46:57 C-46:56.1 | -
what happens if you kill someone by accident | C-46:234 C-46:222 C-46:236 C-46:220 | -
is it a crime to lie in court | C-46:131 C-46:132 | -
how old do you have to be to be charged with a crime | C-46:13 Y-1.5:2 | -
can police search my phone | CONST-1982:8 C-46:487 C-46:487.11 | -
do i have to show police my id | CONST-1982:9 C-46:495 CONST-1982:7 | -
i was arrested and they never read me my rights | CONST-1982:10 | -
break into someones car | C-46:348 C-46:349 C-46:351 C-46:334 C-46:333.1 | -
peeing in public | C-46:173 C-46:175 C-46:174 C-46:180 | -
driving with a suspended licence | C-46:320.18 | auto-043
texting while driving | C-46:320.13 | -
my kid was caught with drugs at school | C-38.8:4 Y-1.5:3 Y-1.5:4 | -
how many cannabis plants can i grow | C-24.5:12 | -
buying beer underage | - | -
i got laid off how much notice should i get | L-2:230 L-2:235 L-2:212 | biz-039
can they fire me while i am on sick leave | L-2:239 L-2:239.1 L-2:240 | -
boss reads my emails | P-8.6:7.3 P-8.6:7 C-46:184 | biz-073
time off when a parent dies | L-2:210 | -
work injury federal employee | L-2:239.1 G-5:4 | -
do i get paid for canada day | L-2:192 L-2:196 L-2:197 | -
how many weeks of maternity benefits | E-5.6:12 E-5.6:22 E-5.6:23 L-2:206 | -
ei for fishermen | E-5.6:153 SOR-96-445:8 SOR-96-445:2 | -
when can i start collecting cpp | C-8:67 C-8:44 C-8:46 | -
how much oas will i get | O-9:7 O-9:3 O-9:8 | -
does cpp pay for a funeral | C-8:57 C-8:44 C-8:42 | -
claim my parents as dependants on taxes | I-3.3:118 | -
rrsp withdrawal to buy a house | I-3.3:146.01 | -
over contributed to my tfsa | I-3.3:207.02 I-3.3:146.2 | -
cra says i owe money from years ago | I-3.3:152 I-3.3:222 I-3.3:165 I-3.3:161 | -
crypto taxes | I-3.3:9 I-3.3:39 I-3.3:38 | -
can the cra take money from my bank account | I-3.3:224 | -
tax on foreign bank account | I-3.3:233.3 I-3.3:126 | -
bank closed my account without telling me | B-1.01:627.17 B-1.01:627.19 B-1.01:627.21 B-1.01:627.12 | -
how much cash can i take on a plane | P-24.501:12 SOR-2002-412:2 | -
cooling off period on a mortgage | B-1.01:627.1 B-1.01:627.28 SOR-2021-181:11 I-15:10 | -
credit card interest rate notice | B-1.01:627.33 SOR-2021-181:72 B-1.01:627.34 B-1.01:627.35 | -
fake charity asking for donations | C-34:52 C-34:74.01 C-46:380 I-3.3:149.1 | -
company keeps calling me to sell duct cleaning | T-3.4:41 T-3.4:41.2 C-34:52.1 | -
influencer didnt say it was an ad | C-34:74.01 C-34:52 C-34:74.02 | biz-065
bring my dog into canada | SOR-91-525: SOR-91-525:4 H-3.3:16 C.R.C.,_c._296:14 C.R.C.,_c._296:16 | -
can i bring meat across the border | H-3.3:16 C.R.C.,_c._296:40 C.R.C.,_c._296:41 SOR-2018-108:21 S-1.1:4 C-52.6:12 | -
plane delayed 5 hours | SOR-2019-150:19 SOR-2019-150:12 SOR-2019-150:14 SOR-2019-150:18 C-10.4:86.11 | -
airline wont give me a refund | SOR-2019-150:17 SOR-2019-150:18 SOR-2019-150:18.2 SOR-2019-150:18.1 | -
my visa ran out | SOR-2002-227:182 I-2.5:47 SOR-2002-227:181 I-2.5:41 | -
bring my parents to canada permanently | I-2.5:12 I-2.5:13 SOR-2002-227:117 SOR-2002-227:130 SOR-2002-227:133 | -
how long do you have to live in canada to become a citizen | C-29:5 | -
is my baby born in the us canadian | C-29:3 | -
deported for shoplifting | I-2.5:36 I-2.5:44 | -
can i work while studying | SOR-2002-227:186 I-2.5:30 SOR-2002-227:212 | -
divorce without going to court | D-3.4:8 D-3.4:7.3 D-3.4:7.7 | -
my husband cheated can i divorce him | D-3.4:8 | -
who gets the kids in a divorce | D-3.4:16 D-3.4:16.1 | -
moving to another province with my kids after divorce | D-3.4:16.9 D-3.4:16.91 D-3.4:16.92 D-3.4:16.93 | -
father not paying support | F-1.4:67 G-2:4 D-3.4:15.1 D-3.4:20 | -
is polygamy legal | C-46:293 | -
sell homemade jam | S-1.1:10 F-27:4 S-1.1:20 | biz-084
broken glass in my food | F-27:4 S-1.1:4 C-46:216 | -
toy hurt my child | C-1.68:14 C-1.68:8 C-1.68:31 C-1.68:7 SOR-2011-17:4 | biz-083
can i download movies for free | C-42:27 C-42:34 C-42:38.1 | -
someone is using my photos on their website | C-42:27 C-42:34 C-42:13 | -
name my company | C-44:10 C-44:12 C-44:11 | biz-006
partner wants to kick me out of the company | C-44:241 C-44:109 C-44:238 | biz-017
do i need to charge hst | E-15:240 E-15:165 E-15:221 | biz-025
company wants to sell my email address | P-8.6:5 P-8.6:6.1 E-1.6:6 P-8.6:7 P-8.6:7.1 | biz-069
gay discrimination at a restaurant | H-6:3 H-6:5 CONST-1982:15 | -
federal government hiring discrimination | H-6:7 H-6:3 P-33.01:77 | -
is the prime minister allowed to own stocks | C-36.65:20 C-36.65:17 C-36.65:4 C-36.65:6 C-36.65:27 | -
what are the rules for flying a drone | SOR-96-433:901.54 SOR-96-433:901.25 SOR-96-433:901.47 SOR-96-433:901.11 SOR-96-433:901.23 | -
can i fish without a licence | F-14:7 F-14:78 F-14:26 | -
parking ticket | - | -
noise complaint at night | C-46:175 C-46:180 | -
rent increase | - | -
patent agent exam | C-33.7:26 C-33.7:27 | -
labour strike replacement workers | L-2:94 | biz-044
pot | C-24.5:8 C-24.5:9 | -
maid | C-46:241.2 | -
assault rifles | C-46:84 SOR-98-462:3 C-46:91 | -
charter | CONST-1982:1 CONST-1982:2 | -
charter of rights | CONST-1982:1 CONST-1982:2 | -
search without a warrant | CONST-1982:8 C-46:487.11 | -
trial within a reasonable time | CONST-1982:11 | -
division of powers | CONST-1867:91 CONST-1867:92 | -
bna act | CONST-1867:1 CONST-1867:3 CONST-1867:91 | -
language rights | CONST-1982:16 | -
someone broke into my car | C-46:334 C-46:348 C-46:322 | ?
neighbour threatened to kill me | C-46:264.1 | ?
my boyfriend hit me | C-46:266 C-46:265 C-46:267 | ?
teacher slapped a student | C-46:43 C-46:266 | ?
can i spank my kid | C-46:43 | ?
someone posted nude photos of me | C-46:162.1 | ?
hit and run penalty | C-46:320.16 | ?
refusing a breathalyzer | C-46:320.15 | ?
how long can police hold me | C-46:503 CONST-1982:9 | ?
can i record a phone call | C-46:184 | ?
carrying pepper spray | C-46:90 C-46:88 C-46:91 SOR-98-462: | ?
how do i get a gun licence | F-11.6:5 F-11.6:7 F-11.6:54 F-11.6:56 | ?
growing weed at home | C-24.5:12 | ?
selling drugs near a school | C-38.8:5 C-38.8:10 | ?
defending myself in a fight | C-46:34 | ?
protecting my house from a burglar | C-46:35 C-46:34 | ?
stealing from my employer | C-46:334 C-46:322 | ?
bad cheque | C-46:362 C-46:364 | ?
someone stole my identity | C-46:402.2 C-46:403 | ?
wearing a mask at a riot | C-46:65 | ?
blackmail | C-46:346 | ?
bribing a police officer | C-46:120 C-46:119 C-46:121 | ?
my flight was cancelled | SOR-2019-150:18 SOR-2019-150:17 SOR-2019-150:19 SOR-2019-150:10 SOR-2019-150:11 SOR-2019-150:12 | ?
lost suitcase | SOR-2019-150:23 | ?
airline bumped me off the flight | SOR-2019-150:15 SOR-2019-150:20 SOR-2019-150:19 | ?
flying a drone near an airport | SOR-96-433:901.47 SOR-96-433:900.06 SOR-96-433:901.14 | ?
how many hours can i work in a week | L-2:171 L-2:169 | ?
do i get overtime | L-2:174 | ?
how much vacation do i get | L-2:184 | ?
my boss is not paying me | L-2:247 L-2:251.01 | ?
fired for no reason | L-2:240 | ?
my boss is bullying me | L-2:125 SOR-2020-130: SOR-2020-130:1 SOR-2020-130:20 | ?
lunch break rules | L-2:169.1 | ?
can i refuse dangerous work | L-2:128 | ?
quit my job can i get ei | E-5.6:30 E-5.6:29 | ?
sick pay from ei | E-5.6:12 E-5.6:21 | ?
looking after my dying mother time off | L-2:206.3 E-5.6:23.1 | ?
when can i get old age pension | O-9:3 | ?
splitting pension after divorce | C-8:55.1 | ?
how is child support calculated | SOR-97-175:3 SOR-97-175:15 D-3.4:15.1 | ?
spousal support | D-3.4:15.2 | ?
move away with my kids after divorce | D-3.4:16.9 D-3.4:16.8 D-3.4:16.92 | ?
how long before i can divorce | D-3.4:8 | ?
hire a nanny from another country | SOR-2002-227:200 I-2.5:30 SOR-2002-227:203 | ?
how do i become a citizen | C-29:5 | ?
can i have two passports | C-29:3 C-29:9 | ?
sponsor my wife | I-2.5:12 I-2.5:13 SOR-2002-227:124 SOR-2002-227:130 | ?
deported for a crime | I-2.5:36 I-2.5:44 | ?
claiming asylum | I-2.5:96 I-2.5:97 I-2.5:99 | ?
lied on my visa application | I-2.5:40 I-2.5:127 | ?
write off my home office | I-3.3:8 I-3.3:18 | ?
tax on selling my cottage | I-3.3:38 I-3.3:39 I-3.3:40 I-3.3:54 | ?
rrsp limit | I-3.3:146 | ?
taking money from rrsp to buy a house | I-3.3:146.01 | ?
tuition tax credit | I-3.3:118.5 | ?
medical expenses on my taxes | I-3.3:118.2 | ?
do i need to charge gst | E-15:148 E-15:165 E-15:240 E-15:166 | ?
how long to keep tax papers | I-3.3:230 | ?
declare bankruptcy | B-3:49 | ?
student loans in bankruptcy | B-3:178 | ?
break my mortgage early | I-15:10 B-1.01:627.17 | ?
highest interest rate allowed | C-46:347 | ?
bank holding my cheque | B-1.01:627.22 B-1.01:627.21 B-1.01:627.24 | ?
is my money safe if the bank fails | C-3:12 C-3:14 C-3:7 | ?
stop spam emails | E-1.6:6 | ?
store charged more than the price on the shelf | C-34:54 C-34:74.05 | ?
companies agreeing on prices | C-34:45 | ?
company leaked my data | P-8.6:10.1 | ?
see what information a company has on me | P-8.6: P-8.6:8 P-8.6:4.9 P-8.6:5 | ?
copy of my government records | P-21:12 A-1:4 | ?
trademark my logo | T-13:30 T-13:19 | ?
start a corporation | C-44:5 C-44:6 C-44:8 | ?
nutrition facts label | C.R.C.,_c._870:B.01.401 C.R.C.,_c._870:B.01.450 | ?
selling vapes to teenagers | T-11.5:8 T-11.5:9 | ?
recall on my car seat | M-10.01:10 SOR-2010-90: SOR-2010-90:1 | ?
importing a car from the states | M-10.01:7 M-10.01:5 SOR-2020-22: | ?
rolling back the odometer | W-6:26 | ?
hunting ducks without a permit | 1994-22:5 SOR-2022-105:5 M-7.01:5 M-7.01:12 | ?
drinking on a boat | C-46:320.14 C-46:320.11 | ?
turned away because of my race | H-6:5 H-6:3 | ?
landlord wont rent to me because i have kids | H-6:6 H-6:3 | ?
jury duty excuse | C-46:632 C-46:638 | ?
who can vote in a federal election | E-2.01:3 | ?
time off to vote | E-2.01:132 | ?
doctor assisted death | C-46:241.2 C-46:241.1 | ?
is abortion legal | - | ?
best pizza in toronto | - | ?
evicted by my landlord | - | ?
seatbelt ticket | - | ?
fence dispute with neighbour | - | ?
probate a will | - | ?
teenager drinking age | - | ?`

// Everyday words must keep finding the obvious section, and quickly. A few
// misses are known, so this holds the line instead of asking for every one.
func TestEverydayQueries(t *testing.T) {
	l := fullLibrary(t)
	var rows, first, third, asked, answered, quiet, wrong int
	var times []time.Duration
	err := l.View(context.Background(), func(r *Reader) error {
		for _, line := range strings.Split(everydayQueries, "\n") {
			part := strings.Split(line, " | ")
			q, sections, question := part[0], strings.Fields(part[1]), part[2]
			begin := time.Now()
			res, err := r.Search(SearchParams{Q: q})
			if err != nil {
				return err
			}
			times = append(times, time.Since(begin))
			ans, err := r.Ask(q, nil)
			if err != nil {
				return err
			}
			if sections[0] != "-" {
				at := slices.IndexFunc(res.Items, func(h Hit) bool {
					return slices.ContainsFunc(sections, func(s string) bool {
						doc, label, _ := strings.Cut(s, ":")
						return pointerDoc(doc) == h.Doc.ID && label == h.Label
					})
				})
				rows++
				if at == 0 {
					first++
				}
				if at >= 0 && at < 3 {
					third++
				} else {
					t.Logf("%q: the section is at %d", q, at+1)
				}
			}
			switch question {
			case "?":
			case "-":
				quiet++
				if len(ans.Questions) > 0 {
					wrong++
				}
			default:
				asked++
				if len(ans.Questions) > 0 && slices.Contains(strings.Fields(question), ans.Questions[0].ID) {
					answered++
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(times)
	slowest := times[len(times)-1]
	t.Logf("%d of %d first, %d in the first three; %d of %d questions answered, %d of %d claimed wrongly; median %v, slowest %v",
		first, rows, third, answered, asked, wrong, quiet, times[len(times)/2], slowest)
	if first*100 < rows*88 || third*100 < rows*93 {
		t.Errorf("only %d of %d first and %d in the first three", first, rows, third)
	}
	if answered*100 < asked*50 || wrong*100 > quiet*8 {
		t.Errorf("%d of %d questions answered and %d of %d claimed wrongly", answered, asked, wrong, quiet)
	}
	if times[len(times)/2] > 60*time.Millisecond || slowest > 400*time.Millisecond {
		t.Errorf("too slow: median %v, slowest %v", times[len(times)/2], slowest)
	}
}

// Searches that once went wrong, and the constitution, whose sections people
// know by other names. The first result must be right.
func TestKnownSearches(t *testing.T) {
	l := fullLibrary(t)
	for _, c := range []struct{ q, doc, label string }{
		{"theft over 5000", "act:C-46", "334"},
		{"cruelty to animals", "act:C-46", "445.1"},
		{"how long is a parental leave", "act:L-2", "206.1"},
		{"can a debt collector call me at work", "act:B-1.01", "627.37"},
		{"right to a lawyer", "act:CONST-1982", "10"},
		{"charter", "act:CONST-1982", "*"},
		{"charter of rights", "act:CONST-1982", "*"},
		{"freedom of speech", "act:CONST-1982", "2"},
		{"search without a warrant", "act:CONST-1982", "8"},
		{"trial within a reasonable time", "act:CONST-1982", "11"},
		{"notwithstanding clause", "act:CONST-1982", "33"},
		{"division of powers", "act:CONST-1867", "91"},
		{"bna act", "act:CONST-1867", "*"},
		{"language rights", "act:CONST-1982", "16"},
	} {
		err := l.View(context.Background(), func(r *Reader) error {
			if _, ok := r.idx.byID[c.doc]; !ok {
				t.Logf("%s is not in this library", c.doc)
				return nil
			}
			res, err := r.Search(SearchParams{Q: c.q})
			if err != nil {
				return err
			}
			if len(res.Items) == 0 || res.Items[0].Doc.ID != c.doc || c.label != "*" && res.Items[0].Label != c.label {
				t.Errorf("%q does not start with %s section %s", c.q, c.doc, c.label)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A bill leads to the Act it became and to nothing else.
	err := l.View(context.Background(), func(r *Reader) error {
		res, err := r.Search(SearchParams{Q: "bill c-5"})
		if err != nil {
			return err
		}
		for _, h := range res.Items {
			if h.Doc.ID != res.Items[0].Doc.ID {
				t.Errorf("bill c-5 also lists %s", h.Doc.ID)
			}
		}
		// No answer is better than a wrong one.
		ans, err := r.Ask("how long is a parental leave", nil)
		if err == nil && len(ans.Questions) > 0 {
			t.Errorf("parental leave is answered by %q", ans.Questions[0].Q)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
