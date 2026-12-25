package store

import "strings"

// pointers names the sections people look for when they use everyday words that
// the law itself does not use. Each line is "words, words = Act:section ...",
// the section a person wants first in front. Sections that are not in the
// library are passed over, but library_test.go checks that each one is.
//
//   - A phrase counts when all its words are in the query, in any order, and it
//     covers enough of the query (see fits): "assault" alone is a question about
//     assault, "assault rifle parts import" is not.
//   - Words of one everyday family are the same word (see families): "stole",
//     "theft" and "steal", or "kid" and "child".
//   - "!word" marks a single word that has one meaning only, so it may stand
//     among more words. "-word" on a line rules the line out.
//   - Lines starting with "#" are headings.
const pointerLines = `
# driving
drunk driving, drinking driving, drunk drive, !dui, !dwi, drive high, high driving, blood alcohol, alcohol limit, impaired operation = C-46:320.14 C-46:320.19 C-46:320.15
penalty drunk driving, penalty dui, sentence dui, sentence drunk driving, fine dui, first dui = C-46:320.19 C-46:320.14 C-46:320.24
refuse breathalyzer, refuse breath test, refuse breath sample, refuse blow, !breathalyzer, roadside breath test, police breath test = C-46:320.15 C-46:320.27
dangerous driving, street racing, reckless driving, stunt driving, careless driving = C-46:320.13 C-46:320.19
hit run, hit and run, leave scene accident, left scene accident, fled scene accident, hit drive away, hit drove off, hit left, fail stop accident = C-46:320.16
police chase, flee police, run from police, running from police, escape police car, evade police = C-46:320.17
driving while suspended, drive suspended, driving suspended licence, driving prohibited, drive banned, driving ban = C-46:320.18 C-46:320.24
car theft, steal car, !carjacking, car thief, !joyriding = C-46:333.1 C-46:335 C-46:354
borrow car without permission, take car without permission, took car without consent = C-46:335
vin tampering, change vin, altered vin, !revin, !revining, fake vin, remove vin = C-46:353.1
odometer rollback, roll back odometer, rolled back odometer, odometer fraud, odometer tampering, !odometer, change mileage = W-6:27 W-6:26
car recall, safety recall, car defect, dangerous car defect = M-10.01:10 M-10.01:10.1 M-10.01:10.5 M-10.01:10.61
import car, importing car, car from usa, car from states = M-10.01:7 M-10.01:5
child car seat, child seat, booster seat = SOR-2010-90:101 SOR-2010-90:200
truck driver hours, trucker hours, hours of service, drive hours = SOR-2005-313:12 SOR-2005-313:13 SOR-2005-313:14
electronic logging device, !eld, trucker logbook, daily log = SOR-2005-313:77 SOR-2005-313:81
# money, loans, competition
credit card rate limit, interest rate limit, maximum interest rate, highest interest rate, criminal interest rate, legal interest rate, loan shark, payday loan, !usury, interest rate too high = C-46:347 SOR-2024-114:2
price fixing, fix prices, fixing prices, wage fixing, no poach, collusion prices, agree prices competitor = C-34:45 C-34:90.1
bid rigging, rigging bids = C-34:47
false advertising, misleading advertising, misleading ad, fake discount, hidden fee, drip pricing, deceptive marketing, greenwashing, fake review = C-34:74.01 C-34:52 C-34:74.02
higher price than advertised, charge more advertised, two price tags, double ticketing, wrong price tag = C-34:54 C-34:74.05
sale price never regular price, fake sale, regular price claim = C-34:74.01
pyramid scheme, ponzi scheme, pyramid selling = C-34:55.1 C-34:55 C-46:206
multi level marketing, !mlm = C-34:55 C-34:55.1
resale price, price maintenance, minimum advertised price = C-34:76
!monopoly, abuse dominance = C-34:79 C-34:78
refuse supply, refuse to deal = C-34:75
run contest, contest rules, promotional contest, !giveaway, !sweepstakes = C-34:74.06 C-46:206
prize scam, won prize pay, won prize fee, lottery scam = C-34:53
merger, merger notification, buy competitor, buying competitor = C-34:92 C-34:114
non compete, !noncompete, competitor agreement = C-34:45 C-34:90.1
!telemarketing, !telemarketer, deceptive telemarketing, do not call list, stop telemarketer = T-3.4:41.2 T-3.4:41 C-34:52.1
!robocall, robo call, scam call, unwanted call = T-3.4:41 T-3.4:41.2 C-34:52.1
spam, spam email, spam text, unwanted email, commercial email, marketing email, marketing text, email marketing, email consent, cold email = E-1.6:6 E-1.6:10 E-1.6:11
unsubscribe, unsubscribe email = E-1.6:11 E-1.6:6
install software without consent, !spyware, !malware = E-1.6:8 C-46:430
# privacy
data breach, privacy breach, breach customer data, leaked personal information, leaked data, stolen customer data, company leaked information = P-8.6:10.1 P-8.6:10.3
privacy policy, collect personal information, customer data, company share personal information, company sell personal information, sell data = P-8.6:5 P-8.6:6.1 P-8.6:7
privacy complaint, complain privacy, report company privacy, company misuse personal information, misuse data, misuse information = P-8.6:11 P-8.6:12
company have my information, information company have, ask company information, ask company personal information, see data company = P-8.6:8 P-8.6:9
monitor employee, employer monitoring, camera work, employer spying = P-8.6:7.3 P-8.6:7
personal information government, my government file, government file on me, privacy act request = P-21:12 P-21:13
access information, freedom information, foi request, atip request, !atip, government records = A-1:4 A-1:6 A-1:11
genetic test, genetic discrimination, dna test insurance = G-2.5:3 G-2.5:4 G-2.5:5
# work
pregnant job, fired pregnant, fire pregnant, pregnant boss = L-2:209.3 H-6:3 L-2:204
wrongful dismissal, unjust dismissal, constructive dismissal, fired without cause, fired no reason, fired unfairly, fire employee, fire someone, boss fire, fire staff, get fired, got fired, fired employee = L-2:240 L-2:230 L-2:235
laid off, layoff, laid off notice, severance, severance pay, notice termination, termination pay, two weeks notice, notice fired = L-2:230 L-2:235
group termination, mass layoff, mass termination = L-2:212
!overtime, work more than 40 hours, extra hours pay = L-2:174 L-2:169 L-2:174.1
unpaid overtime, pay overtime, boss overtime = L-2:174 L-2:247 L-2:251.01
refuse overtime = L-2:174.1 L-2:174
hours of work, maximum hours work, work week, standard hours = L-2:169 L-2:171
minimum wage = L-2:178 L-2:178.1
vacation, how much vacation, paid vacation, vacation pay, vacation days, annual vacation, vacation entitlement, weeks vacation = L-2:184 L-2:184.01 L-2:185
work schedule notice, shift change, change my shift = L-2:173.01 L-2:173.1
work break, lunch break, meal break, coffee break = L-2:169.1
break between shifts, rest between shifts = L-2:169.2
flexible work, flexible schedule, flexible hours, work from home request = L-2:177.1
nursing break, breastfeeding work, pump milk work = L-2:181.2
statutory holiday, stat holiday, general holiday, holiday pay, paid holiday = L-2:192 L-2:196 L-2:197
work on holiday, work stat holiday, work christmas = L-2:197 L-2:192
employer owes me pay, boss not paying me, not pay me, not pay work, boss refuse pay, unpaid pay, late pay, never got pay, pay stolen, steal pay = L-2:247 L-2:251.01 L-2:251.1
pay stub, pay slip, pay statement = L-2:254
deduct from pay, deduction from pay, employer take money pay = L-2:254.1
unpaid intern, !intern, !internship = L-2:167 L-2:167.01
independent contractor, misclassified employee, !misclassification, employee or contractor = L-2:167.1 L-2:167.2
maternity leave, pregnancy leave, pregnant work = L-2:206 E-5.6:22 L-2:206.2
parental leave, paternity leave, leave new baby = L-2:206.1 E-5.6:23 L-2:206.2
sick leave, sick day, paid sick, medical leave = L-2:239 L-2:239.1
bereavement leave, funeral leave, time off funeral, family member die time off = L-2:210
compassionate care, care dying family, care sick parent, care sick family = L-2:206.3 E-5.6:23.1
critically sick child, critical illness leave = L-2:206.4 E-5.6:23.2
domestic violence leave, family violence leave = L-2:206.7
unsafe work, refuse unsafe work, dangerous work, refuse dangerous work, refuse work = L-2:128 L-2:124
workplace safety, safety work = L-2:124 L-2:125
harassment work, workplace bully, sexual harassment, boss harassment = L-2:125 H-6:14 SOR-2020-130:10
discrimination work, job discrimination, discrimination employer = H-6:7 H-6:3 H-6:40
!discrimination, discriminate, human rights, protected grounds = H-6:3 H-6:5 H-6:7
discrimination store, refused service, discrimination service = H-6:5 H-6:3
sexual harassment complaint, human rights complaint, discrimination complaint = H-6:40 H-6:41
equal pay, pay equity, men women pay, gender pay gap = H-6:11 P-4.2:2
retaliation work, punished for reporting, !whistleblower, whistle blower, report employer crime = C-46:425.1 L-2:246.1 P-31.9:19
join union, !unionize, start union, union certification = L-2:8 L-2:24
union dues = L-2:70
strike, !lockout, right strike, go on strike, legal strike = L-2:89 L-2:88.1 L-2:87.2
strike vote = L-2:87.3
replacement worker, scab worker, !scab = L-2:94
employment insurance, qualify ei, ei benefit, ei eligibility, apply ei, !unemployment = E-5.6:7 E-5.6:12 E-5.6:14
quit ei, fired ei, quit job, ei misconduct = E-5.6:30 E-5.6:29
how much ei, ei amount, ei rate = E-5.6:14 E-5.6:17
weeks ei, how long ei = E-5.6:12 E-5.6:10
ei waiting period, ei wait = E-5.6:13
ei overpayment, pay back ei, owe ei, repay ei = E-5.6:43 E-5.6:44 E-5.6:52
sickness ei, ei sick = E-5.6:12 E-5.6:21
self employed ei = E-5.6:152.07 E-5.6:152.02 E-5.6:152.03
ei appeal, ei denied, ei decision, ei refused = E-5.6:112 E-5.6:113
ei fraud, lie ei, ei working = E-5.6:38 E-5.6:135 E-5.6:19
# pensions and benefits
canada pension, !cpp, retirement pension = C-8:44 C-8:46 C-8:67
cpp disability = C-8:44 C-8:42 C-8:56
cpp survivor, survivor pension, cpp spouse die, cpp death = C-8:44 C-8:58 C-8:57
cpp divorce, split pension divorce, split cpp, pension separation = C-8:55.1 C-8:55 C-8:55.11
cpp contributions, cpp deduction = C-8:8 C-8:9 C-8:10
old age security, !oas, old age pension = O-9:3 O-9:7 O-9:8
guaranteed income supplement, low income senior = O-9:11 O-9:12
leave canada oas, live abroad oas, oas outside canada = O-9:9
workplace pension, company pension, pension vesting, leave job pension, pension transfer = P-7.01:17 P-7.01:26 P-7.01:16
disability benefit = C-3.45:4 C-3.45:5
student loan, student loan repayment, repay student loan = S-22.7:15 SOR-95-329:15
# starting and running a business
start corporation, start company, incorporate company, incorporate federally, !incorporate, !incorporation = C-44:5 C-44:6 C-44:7
company name, corporate name, name corporation = C-44:10 C-44:12
director duties, duty director = C-44:122 C-44:102
director liability, director liable, director personally liable = C-44:118 C-44:119 I-3.3:227.1
director unpaid pay, director liable pay = C-44:119 C-44:118
remove director = C-44:109
director conflict interest, conflict of interest director = C-44:120
minority shareholder, shareholder oppression, oppression remedy, squeezed out shareholder = C-44:241 C-44:238
shareholder agreement = C-44:146
pay dividend, declare dividend = C-44:42 C-44:43
significant control, beneficial owner, beneficial ownership = C-44:21.1 C-44:21.21
annual return = C-44:263
annual meeting, shareholder meeting = C-44:133 C-44:143
dissolve company, close company, wind up company = C-44:210 C-44:211
company dissolved not filing, dissolved director, corporation struck = C-44:212 C-44:209
corporate records, minute book = C-44:20 C-44:21
auditor, need auditor, skip audit = C-44:163 C-44:162
company charged crime, charge company, criminal company, corporation criminal liability = C-46:22.1 C-46:22.2
not profit, !nonprofit, start charity, start nonprofit = C-7.75:6 C-7.75:7 I-3.3:149.1
registered charity, charity status = I-3.3:149.1 I-3.3:248
foreign investment, foreigner buy company = I-21.8:11 I-21.8:14
bounced cheque, bad cheque, fake cheque, nsf cheque = C-46:362 C-46:380 SOR-2021-181:10.1
sue federal government, sue government, sue crown = C-50:3 C-50:23
construction payment, prompt payment = F-7.7:9 F-7.7:10
business loan government, small business loan = C-10.2:4 C-10.2:7
electronic signature, digital signature, sign electronically = P-8.6:43 P-8.6:31
# bankruptcy and debt
declare bankruptcy, file bankruptcy, go bankrupt, personal bankruptcy = B-3:49 B-3:158 B-3:168.1
keep bankrupt, keep house bankruptcy, lose bankruptcy, exempt property bankruptcy = B-3:67 B-3:68
how long bankruptcy, bankruptcy discharge, end bankruptcy = B-3:168.1 B-3:172
proposal creditors = B-3:50 B-3:66.12 B-3:66.13
consumer proposal = B-3:66.13 B-3:66.12 B-3:66.11
debts survive bankruptcy, student loan bankruptcy, bankruptcy erase debt = B-3:178
creditor call bankruptcy, stay proceedings bankruptcy, stop creditor bankruptcy = B-3:69.3 B-3:69.2
boss bankrupt pay, employer bankrupt, company bankrupt owe pay = W-0.8:5 W-0.8:7 B-3:81.3
company creditor protection, creditor protection, !ccaa, restructure company = C-36:11.02 C-36:11
debt collector, collection agency, collection call, debt collection, bill collector = B-1.01:627.37 SOR-2021-181:13
garnish pay, !garnishment, tax garnish = I-3.3:224 G-2:4
# banks
unauthorized credit card, steal credit card, lost credit card, credit card charge not mine = B-1.01:627.33 C-46:342
credit card fraud = C-46:342 B-1.01:627.33
credit card statement, minimum payment credit card = B-1.01:627.34 B-1.01:627.35
credit limit increase, credit card limit = B-1.01:627.32
bank complaint, complain bank = B-1.01:627.43 B-1.01:627.45
open bank account, bank refused account = B-1.01:627.17 B-1.01:627.19
cheque hold, bank hold cheque, freeze deposit = B-1.01:627.2 B-1.01:627.21 B-1.01:627.22
bank fee, overdraft fee, nsf fee = B-1.01:627.4 SOR-2021-181:10.1 B-1.01:627.12
bank sold without consent, bank pressure = B-1.01:627.04 B-1.01:627.08 B-1.01:627.09
gift card, gift card expire = B-1.01:627.38 B-1.01:627.39
bank fails, deposit insurance, !cdic, bank goes under = C-3:14 C-3:7
prepay mortgage, mortgage penalty, break mortgage, pay off mortgage early, mortgage early = I-15:10 B-1.01:627.28 SOR-2021-181:11
renew mortgage, mortgage renewal = B-1.01:627.31 SOR-2021-181:12
mortgage interest, mortgage interest rate, interest calculated mortgage = I-15:6 I-15:10
interest not specified, interest rate not stated, loan no interest rate = I-15:3 I-15:4
mortgage insurance, cmhc insurance, low down payment = N-11:8 SOR-2012-282:5
foreigner buy house, foreign buyer, foreigner buy property, non canadian buy house = P-25.2:4 P-25.2:6
right housing = N-11.2:4
legal tender, refuse cash, pay cash = C-52:8
destroy money, burn money, melt coin, deface money = C-52:11 C-46:456
# tax
charge gst, register gst, gst registration, hst registration, charge hst = E-15:240 E-15:221 E-15:165
input tax credit, claim back gst = E-15:169
gst credit = I-3.3:122.5 E-15:169
gst new house, new house rebate, new home rebate = E-15:254 E-15:256
gst rental = E-15:256.2 E-15:254
meal expense, deduct meal, entertainment expense = I-3.3:67.1
home office, home office deduction, work from home tax = I-3.3:18 I-3.3:8
employment expense, deduct work expense = I-3.3:8
tax evasion, tax fraud, cheat tax, lie tax, tax jail = I-3.3:239 I-3.3:238
miss tax deadline, missed tax deadline, late filing, file tax late, late tax return, late tax, not filing tax, do not file tax, forgot file tax = I-3.3:162 I-3.3:150 I-3.3:238
tax return, file tax, tax deadline, tax due date = I-3.3:150
interest tax owing, interest unpaid tax, owe tax interest = I-3.3:161
tax relief, waive tax penalty, taxpayer relief, cancel penalty tax = I-3.3:220
tax objection, dispute tax, disagree tax assessment, object tax assessment, fight cra = I-3.3:165 I-3.3:169
tax audit, cra audit = I-3.3:231.1 I-3.3:231.2
tax reassessment, how far back cra = I-3.3:152
capital gains, capital gain, sell shares tax, sell property tax = I-3.3:38 I-3.3:39
sell house tax, principal residence, sell home tax, principal residence exemption = I-3.3:40 I-3.3:54
flip house, house flipping = I-3.3:12
capital gains exemption, sell small business tax, lifetime capital gains = I-3.3:110.6
!rrsp, rrsp limit, rrsp contribution = I-3.3:146 I-3.3:60
home buyers plan, rrsp house, rrsp buy house = I-3.3:146.01
!rrif = I-3.3:146.3
!resp, education savings = I-3.3:146.1 C-3.6:5
!rdsp, disability savings = I-3.3:146.4
!tfsa, tax free savings = I-3.3:146.2 I-3.3:207.02
!fhsa, first home savings, first house savings = I-3.3:146.6
first time home buyer, first home credit = I-3.3:118.05 I-3.3:146.6 I-3.3:146.01
child benefit, !ccb, baby bonus = I-3.3:122.6 I-3.3:122.61 I-3.3:122.62
child care expense, daycare deduction, daycare tax, deduct child care = I-3.3:63
medical expense, medical expense tax = I-3.3:118.2
disability tax credit = I-3.3:118.3 I-3.3:118.4
charitable donation, donation tax, donation receipt = I-3.3:118.1 I-3.3:110.1
moving expense = I-3.3:62
tuition tax, tuition credit = I-3.3:118.5
student loan interest = I-3.3:118.62
support payment tax, child support tax, spousal support tax = I-3.3:56.1 I-3.3:60.1
tax die, tax dead person, inheritance tax, estate tax, tax estate, final tax return = I-3.3:70 I-3.3:150
gift tax, tax gift, gift family tax, give house child tax = I-3.3:69 I-3.3:73 I-3.3:74.1
income splitting, split income = I-3.3:120.4 I-3.3:74.1
foreign property, foreign income tax, t1135 = I-3.3:233.3 I-3.3:126
leave canada tax, move abroad tax, departure tax, emigrate tax = I-3.3:128.1 I-3.3:2
depreciation, rental depreciation, capital cost allowance = I-3.3:20 I-3.3:13
rental income, rental income tax = I-3.3:9 I-3.3:18 I-3.3:20
tax rate, tax bracket, income tax rate, personal tax rate = I-3.3:117 I-3.3:117.1
corporate tax rate = I-3.3:123 I-3.3:124 I-3.3:125
write off, business expense, tax deduction, deduct expense = I-3.3:18 I-3.3:67
basic personal amount = I-3.3:118
small business deduction, small business tax = I-3.3:125
payroll deductions, withhold tax, source deductions, payroll remittance = I-3.3:153 E-5.6:82 C-8:21
keep records, tax records, keep receipts, keep tax papers = I-3.3:230
instalment tax, tax instalments = I-3.3:156 I-3.3:157
crypto tax, bitcoin tax = I-3.3:9 I-3.3:39
sred credit, research development tax credit = I-3.3:127 I-3.3:37
status indian tax, first nations tax, indian tax exemption, native tax = I-5:87
luxury tax = S-8.35:18 S-8.35:2
# border and travel
bring cash border, cash border, cash across border, take cash, carry cash border, declare cash, 10000 border, 10000 cash border = P-24.501:12 SOR-2002-412:2
declare goods border, customs declaration, declare customs = C-52.6:12 C-52.6:13
lie customs, lie border, not declare border, smuggling, !smuggle = C-52.6:153 C-52.6:159 C-52.6:110
search border, border search phone, border search, search phone border, search laptop border = C-52.6:99 C-52.6:98 C-52.6:99.3
goods seized border, seized customs, customs seizure = C-52.6:110 C-52.6:129
duty free, personal exemption border, shopping usa, alcohol border, bring alcohol = C-54.011:83 I-3:3
flight delay, flight cancel, delayed flight, flight compensation = SOR-2019-150:19 SOR-2019-150:12 SOR-2019-150:18 C-10.4:86.11
flight refund = SOR-2019-150:17 SOR-2019-150:18 SOR-2019-150:18.2
lost baggage, damaged baggage, airline lost baggage, delayed baggage, flight lose baggage = SOR-2019-150:23 C-10.4:86.11
overbooked flight, bumped flight, denied boarding, flight overbooking = SOR-2019-150:20 SOR-2019-150:15 SOR-2019-150:16
tarmac delay, stuck tarmac = SOR-2019-150:8 SOR-2019-150:9
flight seat child, sit with child flight = SOR-2019-150:22
airline complaint, complain airline = C-10.4:85.04 C-10.4:85.05
unruly passenger = A-2:7.41 SOR-96-433:602.05
smoke flight = SOR-96-433:602.06 N-23.6:5
drone, fly drone, drone rules, drone licence, drone airport = SOR-96-433:901.54 SOR-96-433:901.25 SOR-96-433:901.47
passport, canadian passport, get passport, passport application, apply passport = SI-81-86:4 SI-81-86:6
child passport = SI-81-86:7 SI-81-86:8
passport refused, passport cancelled, revoke passport = SI-81-86:9 SI-81-86:10 SI-81-86:10.1
fake passport = C-46:57
!quarantine = Q-1.1:12 Q-1.1:15
boating licence, boat operator card, pleasure craft operator, drive boat = SOR-99-53:3 SOR-99-53:4
# immigration
become citizen, citizenship, get citizenship, apply citizenship = C-29:5 C-29:3
born canada citizen, born abroad citizen, citizen by descent, citizenship child abroad = C-29:3
renounce citizenship, give up citizenship = C-29:9
lose citizenship, revoke citizenship = C-29:10 C-29:7
citizenship oath = C-29:24 C-29:3
dual citizenship = C-29:7 C-29:3
permanent resident, permanent residence, lose permanent residence, pr card, residency obligation = I-2.5:28 I-2.5:46 I-2.5:21
sponsor spouse, sponsor family, sponsor parent, sponsor child, bring spouse canada, family sponsorship = I-2.5:13 I-2.5:12 SOR-2002-227:130 SOR-2002-227:133
fake marriage immigration, marriage convenience, marry for papers = SOR-2002-227:4
work permit, work without permit, work illegally = SOR-2002-227:196 I-2.5:30 SOR-2002-227:200
study permit, student visa, international student work = SOR-2002-227:212 SOR-2002-227:216 I-2.5:30
visitor visa, tourist visa, stay visitor, extend visa = I-2.5:22 SOR-2002-227:179 SOR-2002-227:181
overstay, overstayed visa, visa expired = I-2.5:41 SOR-2002-227:182 I-2.5:47
!refugee, refugee claim, claim refugee = I-2.5:96 I-2.5:99 I-2.5:97
!deportation, !deported, !deport, removal order, deport crime = I-2.5:44 I-2.5:36 I-2.5:48
criminal record enter canada, inadmissible crime, dui enter canada, inadmissible = I-2.5:36
lie immigration, misrepresentation immigration, lie visa application = I-2.5:40 I-2.5:127
humanitarian compassionate, humanitarian grounds = I-2.5:25
immigration medical, immigrate medical, immigrate health, medical inadmissible = I-2.5:38 SOR-2002-227:29
immigration detention = I-2.5:55 I-2.5:57
immigration consultant = I-2.5:91
# crimes against people
assault, common assault, beat up, punch, punched me, hit me, simple assault, slap = C-46:266 C-46:265 C-46:267
assault weapon, bodily harm, assault causing bodily harm = C-46:267
aggravated assault = C-46:268
sexual assault, !rape, !raped, sexually assaulted = C-46:271 C-46:273.1 C-46:265
sexual consent, meaning consent sex = C-46:273.1
domestic violence, domestic abuse, partner violence, spouse hit me, spouse abuse = C-46:266 C-46:718.2 C-46:810 C-46:515
!murder, first degree murder, second degree murder, !homicide = C-46:229 C-46:231 C-46:235
murder parole = C-46:745 C-46:745.4
murder sentence, life sentence, penalty murder = C-46:235 C-46:745
!manslaughter = C-46:234 C-46:236
attempted murder = C-46:239
!infanticide = C-46:233
!kidnapping, !kidnap, unlawful confinement, forcible confinement, locked me in = C-46:279
parent take child, custodial abduction, parental abduction, spouse take child, parental kidnapping = C-46:282 C-46:283
human trafficking = C-46:279.01 C-46:279.04
!stalking, !stalker, !stalked, criminal harassment, harassment, following me = C-46:264
harass phone, phone harassment, prank call = C-46:372 C-46:264
threat, threatened me, death threat, threaten kill, uttering threat, bomb threat = C-46:264.1
fake bomb threat, hoax bomb = C-46:83.231 C-46:372
revenge porn, intimate image, private photo, posted private photo, ex posted photo, nude photo, share nudes, !nudes, naked photo = C-46:162.1
!voyeurism, hidden camera, peeping tom, secretly filmed = C-46:162
child pornography, child porn, child abuse image = C-46:163.1
luring child, online predator, child luring, !grooming = C-46:172.1
age consent, age of consent, legal age sex = C-46:150.1
sexual interference, touch child = C-46:151 C-46:152
!prostitution, buy sex, escort service, sex work, !prostitute = C-46:286.1 C-46:286.2 C-46:286.4
assisted dying, medical assistance dying, medical assistance death, assisted death, assisted suicide, !euthanasia, maid, maid eligibility = C-46:241.2 C-46:241
abandon child, child abandonment, child alone car, child hot car, child in car, leave child alone = C-46:218 C-46:215
child neglect, neglect child, not feeding child, fail provide necessaries = C-46:215 C-46:218
spank, !spanking, spank child, hit my child, discipline child, teacher hit child = C-46:43
criminal negligence = C-46:219 C-46:220 C-46:221
self defence, defend myself, defend yourself, protect myself = C-46:34
defend property, defend my house, protect property, !intruder, shoot intruder = C-46:35 C-46:34
peace bond, restraining order, no contact order, protection order = C-46:810 C-46:810.03 C-46:515
hate speech, hate propaganda, racist speech = C-46:319 C-46:318
hate crime = C-46:718.2 C-46:319 C-46:320.1001
conversion therapy = C-46:320.102 C-46:320.103
forced marriage = C-46:293.1
child marriage, marry under 16, minimum age marry = C-46:293.2
!bigamy, two wives, marry two, already married = C-46:290 C-46:291
!polygamy = C-46:293
marry cousin, marry relative = M-2.1:2 M-2.1:3
!incest = C-46:155
# property crimes
theft, !shoplifting, !shoplift, theft over, theft under, petty theft, theft 5000, theft store = C-46:334 C-46:322
stolen property, buy stolen, stolen goods, fencing stolen = C-46:354 C-46:355
employee theft, theft by employee, theft from employer = C-46:322 C-46:334
!robbery, !robbed, !mugging, !mugged, armed robbery, got robbed = C-46:343 C-46:344
break enter, breaking entering, !burglary, !burglar, home invasion, broke into house = C-46:348 C-46:348.1 C-46:349
burglary tools, break in tools, lock pick = C-46:351
!trespassing, !trespass, !prowling, !prowler = C-46:177 C-46:430
!vandalism, !vandalize, !graffiti, property damage, damage property, keyed my car, slashed tires = C-46:430
!arson, set fire, burn building = C-46:434 C-46:433 C-46:434.1
burn own house insurance = C-46:435 C-46:434.1
false fire alarm, fake fire alarm = C-46:437
fraud, scam, got scammed, !scammed, !swindled, investment scam, sentence fraud = C-46:380 C-46:362
insurance fraud, fake insurance claim, lie insurance claim = C-46:380 C-46:362
!blackmail, !blackmailed, !extortion, !sextortion = C-46:346
!catfishing, catfish online, fake profile, pretend someone online = C-46:403 C-46:402.2 C-46:264
fake identification = C-46:56.1 C-46:366 C-46:368 C-46:57
identity theft, steal identity, name credit card, my name loan, use my name, pretending to be me, !impersonation, identity fraud = C-46:402.2 C-46:403
!hacking, !hacked, !hacker, hacked computer, unauthorized computer = C-46:342.1 C-46:430
steal mail, open mail, open someone mail, mail theft = C-46:356 C-10:48
steal cable, steal internet, steal electricity, steal wifi = C-46:326 C-46:327
dine dash, leave without paying restaurant, skip restaurant bill = C-46:364
fake money, !counterfeit, counterfeit money, fake bill, fake cash = C-46:449 C-46:450 C-46:452
!forgery, forged document, fake document, forged signature, fake id, forged cheque = C-46:366 C-46:367 C-46:368
report money laundering, suspicious transaction, report suspicious transaction = P-24.501:7 P-24.501:9 P-24.501:5
money laundering, launder money, hide dirty money = C-46:462.31 P-24.501:5
insider trading = C-46:382.1 C-44:131
!bribery, !bribe, bribe official = C-46:120 C-46:121 C-46:426
bribe foreign official, foreign bribery = C-45.2:3
!kickback, secret commission = C-46:426
counterfeit goods, counterfeit product, fake bag, fake brand, sell fake, knockoff = T-13:51.01 T-13:20 C-42:42
trade secret, steal trade secret = C-46:391
film movie theatre, record movie theatre = C-46:432
power of attorney theft, power of attorney steal = C-46:331
# animals
cruelty animal, animal abuse, abuse animal, hurt animal, kill animal, poison animal, animal neglect = C-46:445.1 C-46:445 C-46:446
animal fighting, animal fight, dogfighting, cockfighting = C-46:447 C-46:445.1
animal hot car = C-46:445.1 C-46:446
service dog hurt, police dog hurt = C-46:445.01
endangered species, kill endangered = S-15.3:32 S-15.3:33
kill migratory bird, hunt duck, migratory bird, bird nest = M-7.01:5 SOR-2022-105:5
fishing licence, fish without licence, sport fishing = F-14:7 F-14:78
pollute water, pollute river, dump lake = F-14:36 C-15.31:125
# guns
careless gun, unsafe gun = C-46:86
store gun, gun storage, gun safe = SOR-98-209:5 SOR-98-209:6 SOR-98-209:7 C-46:86
transport gun, gun in car = SOR-98-209:10 SOR-98-209:11 C-46:94
illegal gun, unregistered gun, unlicensed gun, gun without licence, gun possession, gun charge = C-46:91 C-46:92 C-46:95
gun licence, buy gun, get gun, own gun, pal licence, possession acquisition licence, gun course = F-11.6:7 F-11.6:5 F-11.6:23
handgun, buy handgun, handgun ban, handgun freeze = F-11.6:12.2 F-11.6:12.1 F-11.6:19
find gun, lost gun, found gun = C-46:105 F-11.6:88
point gun, aim gun = C-46:87
import gun, bring gun canada = F-11.6:35 C-46:103 C-46:104
gun prohibition, take away gun, gun ban order = C-46:109 C-46:110 C-46:111
!knife, carry knife, concealed weapon, carry weapon, pepper spray, brass knuckles, switchblade = C-46:90 C-46:88 C-46:84
weapon dangerous purpose = C-46:88
# drugs
drug possession, possess cocaine, possess heroin, possess drug, drug charge, caught drug, cocaine, heroin, fentanyl, meth = C-38.8:4 C-38.8:5
drug trafficking, sell drug, drug deal, drug dealer, drug dealing, sell cocaine = C-38.8:5
drug import, smuggle drug = C-38.8:6
make drug, drug lab = C-38.8:7
drug overdose, call 911 overdose, good samaritan = C-38.8:4.1 C-24.5:8.1
weed, weed possession, weed legal, carry weed, how much weed, weed limit, 30 grams = C-24.5:8 C-24.5:9
sell weed, weed dealer = C-24.5:10 C-24.5:9
grow weed, weed plant = C-24.5:12
weed border, weed travel, import weed = C-24.5:11
give weed minor, weed teenager = C-24.5:9 C-24.5:8
medical weed = SOR-2018-144:264 SOR-2018-144:266
smoking age, buy cigarette, age buy tobacco, how old cigarette, buy vape, sell cigarette, sell cigarette minor, vape age, vaping age, sell vape = T-11.5:8 T-11.5:9
vape flavour, flavoured vape, vape advertising = T-11.5:30.48 T-11.5:30.1 T-11.5:30.46
smoke work = N-23.6:4 N-23.6:3
# police, court, sentence
obstruct justice, obstruction justice, tamper evidence, tampering evidence, intimidate witness, destroy evidence = C-46:139 C-46:137
obstruct police, resist arrest, resisting arrest = C-46:129
assault police, hit police = C-46:270 C-46:270.01
fake police, impersonate police, pretend police = C-46:130
false police report, lie police, fake police report, public mischief = C-46:140
!perjury, lie court, lie under oath, lie judge = C-46:131 C-46:132
not criminally responsible, insanity, insanity defence, mental disorder defence = C-46:16 C-46:672.34
ignorance law = C-46:19
attempted crime, attempt crime = C-46:24 C-46:463
criminal conspiracy, conspiracy commit crime = C-46:465
accessory after, hide criminal, help criminal escape, help someone hide police = C-46:23 C-46:463
aiding abetting, party to crime = C-46:21 C-46:22
join gang, organized crime, criminal organization, street gang = C-46:467.11 C-46:467.111 C-46:467.12
!terrorism, !terrorist = C-46:83.01 C-46:83.18
!treason = C-46:46 C-46:47
!sabotage = C-46:52 C-46:52.1
riot, !rioting, unlawful assembly, illegal protest = C-46:63 C-46:64 C-46:65
public nudity, naked public, flash someone, !flasher, indecent exposure, indecent act, masturbate public = C-46:173 C-46:174
disturb peace, causing disturbance, drunk public, public intoxication, noisy public = C-46:175
block road, blockade road = C-46:423 C-46:430 C-46:213
!libel, !slander, !defamation, criminal libel = C-46:298 C-46:301 C-46:300
citizen arrest, citizens arrest = C-46:494
arrest without warrant, police arrest me = C-46:495 CONST-1982:9 CONST-1982:10
search warrant = C-46:487 CONST-1982:8
search without warrant, warrantless search, police search car, police search house, police search phone, police search = CONST-1982:8 C-46:487.11 C-46:489 C-46:529.3
police entrapment, police brutality, police excessive force = C-46:26 C-46:25
strip search = CONST-1982:8 C-52.6:98
police take dna, dna sample, dna warrant, dna police, dna order = C-46:487.05 C-46:487.051
police fingerprints, !fingerprints, mugshot = I-1:2
get things back police, police seized property, return seized property = C-46:490 C-46:489.1
breach bail, break bail, violate bail, breach undertaking, breach release order = C-46:145 C-46:524
bail, bail hearing, get bail, released on bail, bail condition = C-46:515 C-46:503 CONST-1982:11
miss court, skip court, fail appear court, missed court date, escape jail, escape custody, escape prison = C-46:145
prison break = C-46:144 C-46:145
job probation, probation period, probation work, probation employee = L-2:230 L-2:240
!probation, probation order, -will = C-46:731 C-46:732.1
breach probation, break probation, violate probation = C-46:733.1
house arrest, conditional sentence = C-46:742.1 C-46:742.3
absolute discharge, conditional discharge = C-46:730
suspended sentence = C-46:731
pay fine, cannot pay fine = C-46:734 C-46:734.7
consecutive sentence, time served, credit jail before trial = C-46:718.3 C-46:719
sentencing principles, sentencing purpose = C-46:718 C-46:718.1 C-46:718.2
!restitution, victim repay, victim compensation = C-46:738 C-46:737
victim rights, crime victim = C-23.7:6 C-23.7:14 C-23.7:15
victim impact statement = C-46:722 C-23.7:15
dangerous offender, long term offender = C-46:753 C-46:753.1
!parole, get parole, parole eligibility, early release jail = C-44.6:102 C-44.6:120 C-44.6:127
!pardon, record suspension, criminal record, clear criminal record, erase criminal record, remove criminal record = C-47:4 C-47:3 C-47:4.1
sex offender registry, sex offender list = C-46:490.012 S-8.7:4 C-46:490.013
youth crime, young offender, teenager charged, child charged crime, teenager jail, teenager arrested = Y-1.5:3 Y-1.5:38 Y-1.5:39 C-46:13
youth name published, name young offender = Y-1.5:110 Y-1.5:111
youth record, youth criminal record, young offender record = Y-1.5:119 Y-1.5:118
parents responsible youth crime, parent notified arrested = Y-1.5:26 Y-1.5:27
age criminal responsibility, child under 12 crime, too young charged = C-46:13 Y-1.5:2
jury duty, jury selection, !juror, excused jury, serve jury = C-46:632 C-46:626 C-46:638
appeal conviction, appeal sentence, appeal criminal = C-46:675 C-46:678 C-46:813
choose trial, trial by jury, judge or jury = C-46:471 C-46:536 C-46:473
statute of limitations, time limit charge, limitation period crime = C-46:786
testify, forced testify, testify against spouse = C-5:4 CONST-1982:13 C-5:5
child witness, child testify = C-5:16.1 C-46:486.1 C-46:715.1
interpreter court = CONST-1982:14 C-46:530
!extradition, extradited = E-23.01:3 E-23.01:7
record phone, record conversation, record someone, !wiretap, !wiretapping, record boss, record police = C-46:184 C-46:183.1
gambling, illegal gambling, online gambling, !betting = C-46:206 C-46:207 C-46:201
!raffle, run lottery, hold lottery, 50 50 draw, run bingo = C-46:207 C-46:206
necessity duress, !duress, forced to commit crime = C-46:17
# family
get divorced, !divorce, grounds divorce, file divorce, !divorced, separated one year = D-3.4:8 D-3.4:3
divorce jurisdiction, where file divorce = D-3.4:3
foreign divorce, divorce another country = D-3.4:22
child support, !childsupport = D-3.4:15.1 SOR-97-175:3
change child support, child support change, reduce child support, change custody, change support order = D-3.4:17 SOR-97-175:14
child support amount, how much child support, calculate child support = SOR-97-175:3 D-3.4:15.1 SOR-97-175:7
not paying child support, unpaid child support, enforce child support, deadbeat parent = F-1.4:67 G-2:4
spousal support, !alimony = D-3.4:15.2 D-3.4:15.3
child custody, custody, parenting time, parenting order, custody child, who gets child, !coparenting, shared custody = D-3.4:16.1 D-3.4:16 D-3.4:16.2
best interests child = D-3.4:16
grandparent visit, grandparent rights, grandparent access, contact order = D-3.4:16.5
move away child, relocate child, moving with child, parent moving = D-3.4:16.9 D-3.4:16.91 D-3.4:16.92
same sex marriage, gay marriage, gay marry, same sex marry = C-31.5:2 C-31.5:4
who can marry, marriage consent = C-31.5:2.1 C-31.5:2.2 C-46:293.2
house on reserve divorce, reserve matrimonial home = F-1.2:20 F-1.2:13
# rights
charter rights, freedom expression, free speech, freedom speech, freedom religion, right protest, freedom assembly, freedom press, fundamental freedoms = CONST-1982:2 CONST-1982:1
limits on rights, reasonable limits = CONST-1982:1
have to vote, must vote, mandatory vote, right vote = CONST-1982:3 E-2.01:3
who vote, voting age, qualify vote, vote abroad = E-2.01:3 CONST-1982:3
right move province, mobility rights, live any province = CONST-1982:6
right life, life liberty security, -insurance = CONST-1982:7
unreasonable search, illegal search, search seizure = CONST-1982:8 C-46:487
detained police, arbitrary detention, police stop me, carding = CONST-1982:9 CONST-1982:10
right lawyer, right counsel, call lawyer, rights arrested, rights arrest, right to attorney, read rights = CONST-1982:10
right silence, remain silent, talk police arrested, right not talk police, answer police question = CONST-1982:7 CONST-1982:11 CONST-1982:10
right trial, speedy trial, fair trial, presumption innocence, innocent until, innocent proven, double jeopardy, trial delay, trial too long, trial reasonable time, trial taking long = CONST-1982:11 C-46:6
cruel unusual punishment = CONST-1982:12
self incrimination = CONST-1982:13 C-5:5
equality rights, equality before law, equal rights = CONST-1982:15 H-6:3
minority language education, french school = CONST-1982:23
charter remedy, enforce charter = CONST-1982:24
who controls criminal law, federal power, parliament power = CONST-1867:91 CONST-1867:92
provincial power, province power = CONST-1867:92 CONST-1867:92A CONST-1867:91
search my phone, police phone, police my phone, look through phone = CONST-1982:8 C-46:487 C-46:489
notwithstanding clause = CONST-1982:33
aboriginal rights, treaty rights, indigenous rights, first nations rights = CONST-1982:35 CONST-1982:25
amend constitution, change constitution = CONST-1982:38 CONST-1982:41
constitution supreme law, law unconstitutional = CONST-1982:52
federal powers, division powers = CONST-1867:91 CONST-1867:92
provincial powers = CONST-1867:92 CONST-1867:91
language rights, right language, english french rights = CONST-1982:16 CONST-1982:20 O-3.01:21
official languages, french services, french service government, service in french, bilingual services = O-3.01:22 CONST-1982:20 O-3.01:21
indian status, status card, register indian, first nations status = I-5:6 I-5:5
reserve land = I-5:18 I-5:20
wheelchair access, accessible canada, disability access, accessibility = A-0.6:5 C-10.4:170 C-10.4:172
# voting
vote id, id vote, voter id, identification vote = E-2.01:143
time off vote, employer vote = E-2.01:132 E-2.01:133
vote twice = E-2.01:281.5
advance poll, vote early = E-2.01:173 E-2.01:171
vote mail, mail ballot = E-2.01:191 E-2.01:190
election sign = E-2.01:322 E-2.01:320
political donation, donate political party, donation limit party = E-2.01:367 E-2.01:363
!lobbying, !lobbyist = L-12.4:5 L-12.4:7
politician conflict interest = C-36.65:4 C-36.65:6
martial law, emergencies act, emergency powers, public order emergency = E-4.5:17 E-4.5:19
# ideas
register trademark, trademark, apply trademark = T-13:30 T-13:19 T-13:12
trademark infringement, steal logo, copy logo, copy my brand, steal brand = T-13:20 T-13:19 T-13:7
trademark last, trademark renewal, trademark expire = T-13:46
patent, patent invention, get patent, patent idea, apply patent = P-4:27 P-4:28.2 P-4:28.3 P-4:42
patent last, patent expire, patent term = P-4:44
patent infringement, copy my invention = P-4:55 P-4:42
copyright infringement, steal content, !piracy, illegal download, download movies illegally, stole my photo, stream pirated = C-42:27 C-42:34 C-42:38.1
copyright last, copyright length, copyright expire, copyright term = C-42:6
own copyright, copyright employee, copyright owner, own photo = C-42:13
register copyright = C-42:54 C-42:53
fair dealing, fair use = C-42:29 C-42:29.1 C-42:29.2
song video, music youtube, song youtube, !mashup = C-42:29.21 C-42:29
copy textbook, photocopy class, copyright teacher = C-42:29.4 C-42:29 C-42:30.3
backup copy, copy dvd = C-42:29.24 C-42:29.22 C-42:41.1
digital lock, unlock phone = C-42:41.1 C-42:41.18
statutory damages copyright, copyright fine = C-42:38.1 C-42:42
industrial design, protect product design = I-9:7 I-9:3 I-9:11
# products, food, health
product recall, dangerous product, unsafe product, toy recall, dangerous toy = C-1.68:31 C-1.68:8 C-1.68:14
report product injury, product incident = C-1.68:14
product label, package label, label language, bilingual label, french label = C-38:10 C.R.C.,_c._417:6 C-38:4
made canada label, made in canada claim, product of canada = C-34:74.01 C-38:7
food allergy, allergen label, peanut label = C.R.C.,_c._870:B.01.010.1
food label, nutrition label, ingredient list = C.R.C.,_c._870:B.01.008.2 C.R.C.,_c._870:B.01.401 S-1.1:6
expired food, best before = C.R.C.,_c._870:B.01.007 F-27:4
spoiled food, unsafe food, sell bad food, food poisoning = F-27:4 S-1.1:4
food licence, sell food province = S-1.1:20 S-1.1:10 SOR-2018-108:28
drug advertising, prescription drug ad = F-27:3 C.R.C.,_c._870:C.01.044
import prescription, medicine from usa, drug from usa, prescription usa, buy medicine online = C.R.C.,_c._870:C.01.045 F-27:8
natural health product = SOR-2003-196:4 SOR-2003-196:5
health care free, medicare, private health care, extra billing = C-6:12 C-6:18 C-6:7
!surrogate, !surrogacy, pay surrogate = A-13.4:6 A-13.4:12
sperm donor, egg donor, buy sperm, sell eggs human = A-13.4:7
cloning human, human cloning = A-13.4:5
hazardous product label, !whmis = H-3:13 H-3:14
dangerous goods, ship dangerous goods, transport dangerous goods = T-19.01:5
# phone, tv, post
cancel phone contract, phone cancellation fee, internet contract cancel, telecom contract = T-3.4:27.04 T-3.4:27.03 T-3.4:24
phone bill paper = T-3.4:27.2
canada post mail, lost mail = C-10:40 C-10:48
canada day holiday, remembrance day holiday, legal holiday = H-5:2 H-5:3 L-2:166
national anthem, o canada = N-2:2 N-2:3
canadian flag, fly flag = N-8.6:2
common law partner, common law spouse, common law tax = I-3.3:248 D-3.4:2
# more
new tire, tire standard, tire safety = SOR-2013-198:3 SOR-2013-198:4
zero emission vehicle, electric vehicle mandate, ev mandate, electric vehicle target, !zev = SOR-2010-201:30.1 SOR-2010-201:30.11 SOR-2010-201:30.12
life jacket, !lifejacket, !pfd = SOR-2010-91:204 SOR-2010-91:205 SOR-2010-91:207
feed bear, feed wildlife = SOR-78-830:5
visit national park, national park rules = N-14.01:16 N-14.01:24
uniform deduct pay, pay uniform = L-2:254.1
patent agent, trademark agent = C-33.7:26 C-33.7:29 C-33.7:33 C-33.7:30
long term disability employer, benefit plan work = L-2:239.2
write constitution, constitution = CONST-1982:52 CONST-1867:91 CONST-1867:92 CONST-1982:38
credit report error, wrong personal information, correct personal information = P-8.6:5 P-8.6:11 P-21:12
appeal deportation, immigration appeal, sponsorship appeal = I-2.5:63 I-2.5:62 I-2.5:64
judicial review immigration, immigration refused, visa refused = I-2.5:72 I-2.5:11 I-2.5:63
enter canada questions, answer immigration officer = I-2.5:16 I-2.5:18
express entry = I-2.5:10.1 I-2.5:12
caregiver work canada, foreign worker employer, temporary foreign worker = SOR-2002-227:200 SOR-2002-227:203 SOR-2002-227:209.3
unpaid tax director = I-3.3:227.1 E-15:323
director resign, resign director = C-44:108
corporate opportunity, dissent rights = C-44:190
issue shares, share classes = C-44:25 C-44:24
amend articles, change company name = C-44:173 C-44:13
personal guarantee bank, bank tied selling, coercive tied selling, force buy bank = B-1.01:627.04 B-1.01:627.08
insurance company fail, insurer solvency = I-11.8:165 W-11:6
seat belt = SOR-2010-90:101 C.R.C.,_c._1038:210
quebec separation, province separate, secession = C-31.8:1 C-31.8:2 C-31.8:3
senate appointment, become senator, senator qualification = CONST-1867:23 CONST-1867:24
residential schools reconciliation, undrip = U-2.2:4 U-2.2:5
online streaming, canadian content, crtc licence = B-9.01:3 B-9.01:9
news link, facebook news = O-9.3:6 O-9.3:2
plastic ban, single use plastic = SOR-2022-138:3 SOR-2022-138:2
assault rifle, banned gun, prohibited gun = C-46:84 SOR-98-462:3
# everyday wording for the topics above
text me stop, spouse text me, keep text me, keep call me, keep contact me, not leave me alone, spouse keeps call, show up my house, cyberbullying, online harass, harass online = C-46:264 C-46:372 C-46:162.1
!steal, stole my, stole from me, steal my, pickpocket, porch pirate, package stolen, bike stolen, phone stolen, embezzlement, !embezzled = C-46:334 C-46:322
kill accident, accidentally kill, killed by accident, accidental death, cause death accident = C-46:234 C-46:236 C-46:220 C-46:222
drive kill, car kill, crash kill, impaired death, dangerous driving death, drunk driving death = C-46:320.21 C-46:320.13 C-46:320.14
how old charge crime, old charged crime, minimum age crime, young arrested = C-46:13 Y-1.5:2 Y-1.5:3
show police id, police ask id, identify police, give police name = CONST-1982:9 CONST-1982:7 C-46:495
pee public, !urinate, !urinating, !peeing, sex public = C-46:173 C-46:174 C-46:175
text driving, texting while driving, phone while driving, drive phone, distracted driving = C-46:320.13
read my email, employer read email, employer spy, employer track, employer gps, employer camera = P-8.6:7.3 P-8.6:7 C-46:184
parent die work, time off death, day off funeral, family die work, spouse die work, grandparent die = L-2:210
work injury, injured work, hurt work, hurt at work, workers compensation, work accident = L-2:239.1 G-5:4 L-2:124
pay canada day, off canada day, work canada day, work holiday, pay stat holiday = L-2:192 L-2:196 L-2:197
maternity benefit, maternity ei, pregnant ei, pregnancy benefit, ei baby, weeks maternity = E-5.6:22 E-5.6:12 E-5.6:23
ei fishermen, ei fisher, ei fishing = SOR-96-445:8 SOR-96-445:2 E-5.6:153
outside canada ei, ei travel, ei vacation = E-5.6:37 E-5.6:18
cra owe, owe cra, cra debt, tax debt, cra old debt = I-3.3:222 I-3.3:161 I-3.3:152
cra bank account, cra freeze account, cra take money, cra take pay, cra seize = I-3.3:224 I-3.3:225 I-3.3:223
foreign bank account, offshore account, money overseas, overseas account = I-3.3:233.3 I-3.3:126
bank close account = B-1.01:627.17 B-1.01:627.19 B-1.01:627.12
cash plane, cash flight, cash airport, travel cash, money airport, 10000 airport, money border = P-24.501:12 SOR-2002-412:2 C-52.6:12
cooling off, cooling off period, cancel bank product = B-1.01:627.1 B-1.01:627.11
credit card interest, credit card rate = B-1.01:627.34 B-1.01:627.35 SOR-2021-181:72
fake charity, charity scam, donation scam = C-34:52 C-46:380 C-34:74.01
!keeps call sell, company keeps call, sales call, stop sales call, call me sell = T-3.4:41 T-3.4:41.2 C-34:52.1
!influencer, sponsored post, undisclosed ad, paid review, testimonial = C-34:74.01 C-34:74.02 C-34:52
visa ran out, visa run out, permit expired, status expired, visa expire, out of status = SOR-2002-227:182 I-2.5:47 I-2.5:41
bring parent canada, bring family canada, bring spouse, sponsor parent grandparent, super visa, bring child canada = I-2.5:12 I-2.5:13 SOR-2002-227:117 SOR-2002-227:130
child born us, baby born usa, child born abroad, born outside canada, child born canada, born canada = C-29:3
citizenship test, citizenship exam, language citizenship, english citizenship = SOR-93-246:15 SOR-93-246:14 C-29:5
adopt child abroad, adopted child citizen, international adoption = C-29:5.1 I-3.3:118.01
crime citizenship, criminal record citizen, citizenship refused = C-29:22 C-29:5
work while studying, student work, study without permit, study canada = SOR-2002-227:186 SOR-2002-227:188 I-2.5:30
refugee hearing, refugee refused, refugee denied = I-2.5:170 I-2.5:110 I-2.5:112
come back after deported, return after deported, reenter canada = I-2.5:52
smuggle people, human smuggling, people smuggling = I-2.5:117 I-2.5:118 I-2.5:20.1
not pay support, support arrears, support not paid, owes child support, collect child support = F-1.4:67 G-2:4 D-3.4:20
divorce without court, divorce mediation, uncontested divorce, divorce agreement = D-3.4:7.3 D-3.4:7.7 D-3.4:8
!adultery, spouse cheated, spouse cheating = D-3.4:8 D-3.4:11
home bakery, homemade food, sell homemade, sell food home, sell food, bake sale = F-27:4 S-1.1:20 S-1.1:10
glass food, bug food, food sick, sick from food, hair food, metal food, food made me sick = F-27:4 S-1.1:4 C-46:216
toy hurt, product hurt, product injured, product injury, defective product, product exploded, unsafe toy = C-1.68:14 C-1.68:8 C-1.68:31
download movie, movie free, torrent, !torrenting, stream free, !pirated, use my photo, using my photo, copied my work = C-42:27 C-42:34 C-42:38.1
kick out company, partner push out company, business partner dispute, force out shareholder, freeze out shareholder = C-44:241 C-44:109
sell my email, sell email list, buy email list, sell my information, share my information = P-8.6:5 P-8.6:6.1 P-8.6:7 E-1.6:6
refuse hire, not hired, hire discrimination, hiring discrimination, interview question discrimination, job application discrimination = H-6:7 H-6:8 H-6:3
age discrimination, disability discrimination, religion discrimination, sex discrimination, transgender discrimination, gay discrimination = H-6:3 H-6:7 H-6:5 CONST-1982:15
accommodate disability, religious accommodation, duty accommodate = H-6:15 H-6:3
prime minister stock, minister stock, politician stock, minister own share, politician gift, minister gift, prime minister ethics = C-36.65:17 C-36.65:20 C-36.65:11 C-36.65:4
drug label, drug product label, medicine label = C.R.C.,_c._870:C.01.004 F-27:9
# more crimes and courts
grave, dead body, dig up grave, hide body, hide dead body = C-46:182
hijack plane, !hijacking, !hijacker = C-46:76 C-46:77
!poison, poison someone, !poisoning, spiked drink, drink spiked, drug drink = C-46:245 C-46:246
suicide, help suicide, encourage suicide = C-46:241 C-46:241.2
!choke, !choking, !strangle, !strangled, strangling = C-46:267 C-46:246
spit on me, pushed me, shoved me, someone hit me, slapped me, got beaten, fist fight, bar fight = C-46:266 C-46:265 C-46:267
animal sex, !bestiality = C-46:160
obscene, !obscenity, porn illegal = C-46:163
fake uniform, military uniform, !stolen valour = C-46:419
unattended fire, !campfire, careless fire, accidentally fire house = C-46:436
bank note copy, photocopy money, print money = C-46:457 C-46:449
card skimmer, !skimming, !skimmer = C-46:342.01 C-46:342
forged prescription, fake prescription, double doctoring = C-38.8:4 C-46:366 C-46:368
hostage, take hostage = C-46:279.1
squatter, someone not leave my house, refuse leave my house, unlawfully in house = C-46:349 C-46:35 C-46:177
speak police, police question me = CONST-1982:7 CONST-1982:10
plead guilty, plea bargain, plea deal, guilty plea = C-46:606 C-46:726
trial without me, attend own trial, absent trial = C-46:650 C-46:475
publication ban, name published court, victim name published = C-46:486.4 C-46:486.5 C-46:539
testify video, testify by video, testify behind screen = C-46:714.1 C-46:486.2
legal aid appeal, court appointed lawyer, cannot afford lawyer, free lawyer = C-46:684 CONST-1982:10
summary conviction penalty, maximum summary, summary offence = C-46:787 C-46:786
criminal public office, politician convicted = C-46:750
victim surcharge = C-46:737
appeal supreme court, supreme court appeal = S-26:40 S-26:58
judicial review, challenge government decision, review federal decision = F-7:18.1 F-7:18
tax court, tax appeal, appeal cra = I-3.3:169 T-2:12 T-2:18
witness protection = W-11.2:5 W-11.2:6
complain police, rcmp complaint, complaint against police = R-10:45.53 R-10:45.56
complain judge, judge complaint = J-1:90 J-1:95
!desertion, !awol, absent without leave = N-5:88 N-5:90
# more daily life
noise complaint, loud party, loud neighbour, loud music = C-46:175 C-46:180
census, refuse census, !statscan = S-19:31 S-19:8
social insurance number, sin number, sin card = E-5.6:138 E-5.6:139
veteran pension, veteran disability, veteran benefit, injured veteran = C-16.8:45 C-16.8:18 C-16.8:56.6 P-6:21
northern resident, northern living, live north tax = I-3.3:110.7
adoption expense, adoption tax = I-3.3:118.01
tips tax, tip income, employee gift tax, taxable benefit, company car tax = I-3.3:5 I-3.3:6
renovation tax, home accessibility = I-3.3:118.04
transfer tuition = I-3.3:118.9 I-3.3:118.5
dependant tax, claim parent tax, claim child tax, claim spouse tax, eligible dependant, caregiver credit = I-3.3:118
trust tax, family trust = I-3.3:104 I-3.3:108
train track, walk train track, cross train track, !railroad = R-4.2:26.1
laser plane, laser pointer = SOR-96-433:601.20
phone plane, phone flight, electronics flight = SOR-96-433:602.08
drunk flight, drink flight, drunk plane = SOR-96-433:602.04 A-2:7.41
wheelchair flight, airline wheelchair, damaged wheelchair = SOR-2019-244:35 SOR-2019-244:61 C-10.4:172
whale approach, !whale, marine mammal, seal disturb = SOR-93-56:7
exotic animal, import animal, ivory, bring reptile = W-8.5:6 H-3.3:16
import dog, bring dog, bring animal canada, bring cat, dog rabies = H-3.3:16 H-3.3:19
bring meat, bring food canada, bring food border, bring fruit, import plant, bring plant = H-3.3:16 P-14.8:7 SOR-2018-108:21 C-52.6:12
!pesticide, weed killer, bug spray = P-9.01:6 P-9.01:7
clothing label, fabric label = T-10:3 T-10:5
gold mark, jewellery mark, fake gold, silver mark = P-19:3 P-19:4
electricity meter, gas meter, hydro meter = E-4:12 E-4:16
gas pump, short weight, wrong weight, scale wrong, less than label = W-6:33 W-6:8 W-6:24
competition complaint, report price fixing, report competition = C-34:10 C-34:9 C-34:36
exclusive dealing, tied selling = C-34:77
young worker, hire teen, minimum age work, employ child = L-2:179
reservist leave, military leave = L-2:247.5
doctor appointment work, medical appointment work = L-2:181.1 L-2:206.6
personal leave, family leave, personal day = L-2:206.6
reprisal work, punish leave, dismiss leave, dismiss sick, dismiss medical = L-2:239 L-2:239.1 L-2:209.3 L-2:246.1
ballot photo, ballot selfie, picture ballot = E-2.01:281.8
non citizen vote, foreigner vote, vote not citizen = E-2.01:281.3 E-2.01:3
fake election news, false election, election misinformation = E-2.01:91
foreign interference = F-29.2:5 E-2.01:282.4
next election, election date, how often election = E-2.01:56.1 CONST-1982:4 CONST-1867:50
king role, head state, governor general = CONST-1867:9 CONST-1867:10
how many mp, seats commons = CONST-1867:51 CONST-1867:37
provincial trade barrier, trade between provinces = CONST-1867:121
judge appoint, appoint judge = CONST-1867:96 CONST-1867:99 S-26:4
right association, freedom association, freedom conscience = CONST-1982:2
protest legal, !protest = CONST-1982:2 C-46:63
property rights, own property right = C-12.3:1
gender equality, men women equal = CONST-1982:28 CONST-1982:15
government override charter, ignore charter, province ignore charter, override charter = CONST-1982:33
mail dangerous, mail prohibited, send mail illegal, lost package = C-10:40 C-46:381
# gaps found with a second set of questions
teacher slapped, teacher hit, teacher hit student = C-46:43 C-46:266
police hold me, how long police hold, held police, held without charge, jail without charge = C-46:503 CONST-1982:9
care dying, look after dying, look after sick, look after mother, care sick mother, care sick child, sick child leave = L-2:206.3 L-2:206.4 E-5.6:23.1 L-2:206.6
sick ei, sick benefit ei, ei sick pay = E-5.6:12 E-5.6:21
hire nanny, foreign nanny, hire foreign worker, hire foreigner = SOR-2002-227:200 SOR-2002-227:203 I-2.5:30
dual citizen, two citizenships, two passports = C-29:3 C-29:9
sell cottage, sell rental property, sell land, sell second house = I-3.3:38 I-3.3:39 I-3.3:40 I-3.3:54
price shelf, price tag, charged more than price, wrong price till, scanned price = C-34:54 C-34:74.05
information company has on me, what company knows about me, see my personal information = P-8.6:8 P-8.6:5
trademark logo, trademark name, trademark brand = T-13:30 T-13:19 T-13:12
drink boat, drunk boat, alcohol boat, drink canoe = C-46:320.14 C-46:320.11
!racism, because of my race, turned away race, refused service race, race discrimination = H-6:5 H-6:3
landlord child, landlord discrimination, rent refused child, rent discrimination = H-6:6 H-6:3
who can vote, right to vote, can i vote, vote federal election, qualified vote, register to vote = E-2.01:3 CONST-1982:3 E-2.01:6
forced union, union mandatory = L-2:70 L-2:68 L-2:95
!spying, spy on me, government surveillance = C-23:12 C-23:21 P-21:12
bank sold me, bank mislead, bank add product = B-1.01:627.08 B-1.01:627.09 B-1.01:627.04
company refuse sell, supplier refuse = C-34:75
smoke weed park, weed park = C-24.5:8 N-14.01:16
`

// families lists everyday words that mean the same when looking for a pointer.
// The match is by stem, or by the exact word when it is written with "=".
const families = `
child: child, kid, son, daughter, baby, toddler, infant, newborn, =children
teen: teen, teenager, teenage, minor, underage, youngster
youth: youth, young
employer: employer, boss, manager, supervisor
employee: employee, worker, staff
police: police, policeman, cop, officer, rcmp, policing
car: car, vehicle, auto, automobile, truck, van, suv, pickup, motorcycle
weed: weed, pot, cannabis, marijuana, marihuana, joint
gun: gun, firearm, rifle, shotgun, pistol
handgun: handgun, revolver
steal: steal, =stole, =stolen, theft, thief, =thieves
dismiss: dismiss, dismissal, =fired, =firing, terminated, sacked
pay: pay, =paid, wage, salary, paycheque, paycheck
spouse: spouse, husband, wife, =wives, partner, girlfriend, boyfriend, ex
flight: flight, plane, airplane, airline, flying, =flew
baggage: baggage, luggage, bag, suitcase
buy: buy, =bought, purchase
sell: sell, =sold, sale
fake: fake, counterfeit, forged, phony, bogus, =false
company: company, business, corporation, firm
marry: marry, marriage, =married, wedding
die: die, =dies, death, =dead, =dying, =died, deceased, passed
lie: lie, =lying, =lied, =lies
drunk: drunk, impaired, intoxicated
drive: drive, =drove, =driven, driver
probate: =probate, =probated
boat: boat, vessel, ship
phone: phone, cellphone, telephone, smartphone
harass: harass, =bullying, bully, =bullied
hurt: hurt, injure, injury, =harming, =harmed
animal: animal, dog, cat, pet, puppy, kitten
jail: jail, prison, imprisonment, penitentiary
parent: parent, mom, mother, dad, father
run: run, =ran, running
sue: sue, =suing, =sued
lose: lose, =lost, losing
find: find, =found
break: break, =broke, =broken
leave: leave, =left
keep: keep, =kept
take: take, =took, =taken
bring: bring, =brought
give: give, =gave, =given
get: get, =got, =getting
make: make, =made
send: send, =sent
write: write, =wrote, =written
hide: hide, =hid, =hidden
house: house, home, condo, apartment
lawyer: lawyer, attorney, solicitor
citizen: citizen, citizenship
bankrupt: bankrupt, bankruptcy, insolvent
vote: vote, voter, voting
move: move, relocate, relocation
road: road, street, highway
cocaine: cocaine, heroin, meth, fentanyl, methamphetamine, crack
usa: usa, =states, america, american
cheque: cheque, check
work: work, job, workplace, employment
complain: complain, complaint
teacher: teacher, school
refugee: refugee, asylum
gay: gay, lesbian
abuse: abuse, abusive
nude: nude, nudes, naked
delay: delay, late
indian: indian, indigenous
organize: organize, organise, organized, organised
defend: defend, protect
bomb: bomb, explosive
`

// Words that matter to a phrase but not to how much of a query it covers.
var smallWords = wordSet(`not no without cannot over under after before while because until again every other
	never only same very around into per someone somebody anybody something everything nothing everyone people
	use using used try trying tried want wants wanted new old first time one two three just going gonna wanna im ive
	help go going called call said says told ask asked guy guys friend lady dude`)

// Provinces make their own labour standards, so the federal ones are the wrong
// answer when a province is named.
var provinceWords = wordSet(`ontario quebec alberta manitoba saskatchewan bc nova newfoundland labrador yukon
	nunavut pei brunswick toronto montreal vancouver calgary`)

type pointer struct {
	words  []string // family or stem
	weight int      // meaningful words count 10, small ones 1
	big    int      // meaningful words
	sure   bool     // written with "!"
	line   int
}

type pointerLine struct {
	to  [][2]string // document id and section, best first
	not []string    // words that rule the line out
}

var familyStem, familyWord = func() (stems, words map[string]string) {
	stems, words = map[string]string{}, map[string]string{}
	for _, line := range strings.Split(families, "\n") {
		name, list, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		for _, w := range strings.Split(list, ",") {
			w = strings.TrimSpace(w)
			if exact, ok := strings.CutPrefix(w, "="); ok {
				words[exact] = "~" + name
			} else {
				stems[Stem(w)] = "~" + name
			}
		}
	}
	return stems, words
}()

// family brings a folded word to the form pointers are compared in.
func family(w string) string {
	if f := familyWord[w]; f != "" {
		return f
	}
	for _, alt := range sameWords[w] { // licence and license: one of the two
		if len(alt) == 1 && alt[0] < w {
			w = alt[0]
		}
	}
	s := Stem(w)
	if f := familyStem[s]; f != "" {
		return f
	}
	return s
}

func isSmall(w string) bool { return stopWords[w] || askWords[w] || talkWords[w] || smallWords[w] }

var pointers, pointerTo = func() (ps []pointer, lines []pointerLine) {
	for _, line := range strings.Split(pointerLines, "\n") {
		left, right, ok := strings.Cut(line, " = ")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		var l pointerLine
		for _, t := range strings.Fields(right) {
			id, sec, _ := strings.Cut(t, ":")
			l.to = append(l.to, [2]string{pointerDoc(id), sec})
		}
		for _, phrase := range strings.Split(left, ",") {
			phrase = strings.TrimSpace(phrase)
			if not, ok := strings.CutPrefix(phrase, "-"); ok {
				l.not = append(l.not, family(not))
				continue
			}
			p := pointer{line: len(lines), sure: strings.HasPrefix(phrase, "!")}
			for _, w := range foldWords(phrase) {
				p.words = append(p.words, family(w))
				if isSmall(w) {
					p.weight++
				} else {
					p.weight += 10
					p.big++
				}
			}
			ps = append(ps, p)
		}
		lines = append(lines, l)
	}
	return ps, lines
}()

// pointerDoc turns "C-46" or "SOR-2019-150" into a document id.
func pointerDoc(s string) string {
	for _, reg := range []string{"SOR-", "SI-", "C.R.C."} {
		if strings.HasPrefix(s, reg) {
			return "reg:" + s
		}
	}
	return "act:" + s
}

// fits reports whether a phrase says enough of a query with n meaningful words.
// A longer phrase is less likely to be there by accident.
func (p *pointer) fits(n int) bool {
	share := float64(p.big) / float64(max(n, 1))
	switch {
	case p.sure && len(p.words) > 1:
		return share >= 0.2
	case p.big >= 3:
		return share >= 0.33
	case p.big == 2 || len(p.words) > 1:
		return share >= 0.4
	case p.sure:
		return share >= 0.33
	}
	return n <= 1
}

const maxPointed = 6

// pointed returns the sections that the everyday words of a query stand for,
// best first. The phrase that explains the most words wins; phrases that
// explain as much follow. keep, when given, chooses the sections that count.
func (q *query) pointed(keep func(doc, section string) bool) [][2]string {
	have, big, province := map[string]bool{}, map[string]bool{}, false
	put := func(w string) {
		f := family(w)
		have[f] = true
		if !isSmall(w) && !isDigits(w) {
			big[f] = true
		}
		province = province || provinceWords[w]
	}
	for i := range q.units { // not the tokens: a unit may hold a corrected spelling
		u := &q.units[i]
		if u.negative {
			have["not"] = true
			continue
		}
		for _, w := range u.words {
			put(w)
		}
		if i > 0 && u.number && q.units[i-1].number && len(u.words[0]) == 3 { // 10,000
			have[q.units[i-1].words[0]+u.words[0]] = true
		}
		key := strings.Join(u.words, " ")
		if i+1 < len(q.units) && len(u.words) == 1 && len(q.units[i+1].words) == 1 {
			next := q.units[i+1].words[0]
			for _, alt := range sameWords[key+" "+next] { // "trade mark"
				if len(alt) == 1 {
					put(alt[0])
					delete(big, family(next))
				}
			}
		}
		for _, alt := range sameWords[key] { // "e-mail", "childcare"
			for _, w := range alt {
				if len(alt) != len(u.words) {
					have[family(w)] = true
				}
			}
		}
	}
	if have["cannot"] {
		have["not"] = true
	}
	var out [][2]string
	usable := func(l *pointerLine) (to [][2]string) {
		for _, w := range l.not {
			if have[w] {
				return nil
			}
		}
		for _, t := range l.to {
			if province && t[0] == "act:L-2" || keep != nil && !keep(t[0], t[1]) {
				continue
			}
			to = append(to, t)
		}
		return to
	}
	best := 0
next:
	for i := range pointers {
		p := &pointers[i]
		if p.weight < best || !p.fits(len(big)) {
			continue
		}
		for _, w := range p.words {
			if !have[w] {
				continue next
			}
		}
		to := usable(&pointerTo[p.line])
		if len(to) == 0 {
			continue
		}
		if p.weight > best {
			best, out = p.weight, nil
		}
		out = append(out, to...)
	}
	seen, kept := map[[2]string]bool{}, out[:0]
	for _, t := range out {
		if !seen[t] && len(kept) < maxPointed {
			seen[t] = true
			kept = append(kept, t)
		}
	}
	return kept
}
