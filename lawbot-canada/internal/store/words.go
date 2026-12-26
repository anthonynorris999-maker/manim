package store

import "strings"

// sameWords holds spellings that mean exactly the same thing. They always count.
//
// likeWords maps everyday words to the words the law uses. They count when the
// plain words find little, and always when answering a question. Keys are stems.
//
// Other tables are built from these when the program starts, so they are filled
// here and not in an init function, which would run after those tables.
var sameWords, likeWords = func() (sameWords, likeWords map[string][][]string) {
	sameWords, likeWords = map[string][][]string{}, map[string][][]string{}
	// Each line is a group of spellings.
	for _, line := range strings.Split(sameSpelling, "\n") {
		var group [][]string
		for _, w := range strings.Split(line, ",") {
			if f := foldWords(w); len(f) > 0 {
				group = append(group, f)
			}
		}
		for i, w := range group {
			for j, o := range group {
				if i != j {
					key := strings.Join(w, " ")
					sameWords[key] = append(sameWords[key], o)
				}
			}
		}
	}
	// Each line is "everyday words = legal words, legal words".
	for _, line := range strings.Split(legalWords, "\n") {
		left, right, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		var to [][]string
		for _, w := range strings.Split(right, ",") {
			if f := foldWords(w); len(f) > 0 {
				to = append(to, f)
			}
		}
		for _, w := range strings.Split(left, ",") {
			var stems []string
			for _, f := range foldWords(w) {
				stems = append(stems, Stem(f))
			}
			if key := strings.Join(stems, " "); key != "" {
				likeWords[key] = append(likeWords[key], to...)
			}
		}
	}
	return sameWords, likeWords
}()

const sameSpelling = `
license, licence
licenses, licences
licensed, licenced
defense, defence
defenses, defences
offense, offence
offenses, offences
labor, labour
harbor, harbour
harbors, harbours
neighbor, neighbour
color, colour
favor, favour
honor, honour
behavior, behaviour
endeavor, endeavour
rigor, rigour
center, centre
centers, centres
meter, metre
liter, litre
theater, theatre
fiber, fibre
judgement, judgment
judgements, judgments
acknowledgement, acknowledgment
enrollment, enrolment
fulfillment, fulfilment
installment, instalment
installments, instalments
counseling, counselling
traveler, traveller
jewelry, jewellery
aluminum, aluminium
tire, tyre
tires, tyres
program, programme
trademark, trade mark
trademarks, trade marks
email, e mail
emails, e mails
airplane, aeroplane
cannabis, marihuana, marijuana
gray, grey
mold, mould
plow, plough
pretense, pretence
skillful, skilful
willful, wilful
willfully, wilfully
odometer, odometers
co operative, cooperative
co operatives, cooperatives
childcare, child care
healthcare, health care
payday, pay day
paycheck, pay cheque
airbag, air bag
airbags, air bags
seatbelt, seat belt
seatbelts, seat belts
towtruck, tow truck
whistleblower, whistle blower
antispam, anti spam
nonprofit, not for profit, non profit
`

const legalWords = `
car, auto, automobile, vehicule = motor vehicle, vehicle, passenger car
truck, pickup, van, suv = motor vehicle, vehicle, truck
motorbike = motorcycle, motor vehicle
trailer = trailer, vehicle
car dealer, auto dealer, dealership = dealer, seller, vendor
car seat, booster = child restraint, restraint system, booster seat
recall, recalls = notice of defect, notice of non compliance, defect
defective, faulty, lemon = defect, defective
airbag = occupant protection, air bag
odometer rollback, rolled = odometer
vin = vehicle identification number
tint, tinted = glazing
exhaust, muffler = emission, noise emission
smog, pollution = emission
drunk driving, drinking driving, impaired driving, dui, dwi = operation while impaired, impaired, blood alcohol concentration, conveyance
breathalyzer, breathalyser = approved instrument, breath sample, approved screening device
driving = operation, operate, drive
speeding, street racing = dangerous operation, speed
hit run = failure to stop after accident
suspended = suspended, prohibited, disqualified
crash, collision, accident = collision, accident
carjacking, stolen, steal, stealing, stole, theft car = theft, stolen
joyride = motor vehicle theft, taking motor vehicle without consent
chop shop = altering, vehicle identification number
electric vehicle, ev, evs = zero emission vehicle, electric vehicle
import car = importation, import
insurer, insurance company = insurer, insurance company, company
coverage, insured = insurance, insured, policy
claim = claim, loss, indemnity
premium = premium
broker, agent = broker, agent
adjuster = adjuster, insurance
payout, compensation = compensation, indemnity, benefits
deny, denied, refuse, refused = refusal, refuse, deny
cancel, cancelled, cancellation = cancellation, termination, terminate
scam, scams, scammed, con, swindle = fraud, false pretence, false or misleading
fake, phony, bogus = false, counterfeit, forged, misleading
lie, lying, lied = false statement, misrepresentation, perjury
false advertising, misleading ad, misleading ads = false or misleading representation, misleading advertising
ad, ads, advert = advertising, advertisement, representation
spam, junk = commercial electronic message, unsolicited
text message, text messages, texting = commercial electronic message, electronic message
robocall, robocalls, telemarketer, telemarketers = telemarketing, unsolicited telecommunications, automated calling
hidden fees, drip = drip pricing, misleading representation, price
company, companies, business, businesses, firm = corporation, company, business, organization
startup, start business, open business = incorporation, corporation, articles of incorporation
incorporate, incorporating = incorporation, articles of incorporation, certificate of incorporation
shareholder, shareholders, stockholder = shareholder
boss, bosses = employer
fire, fired, firing, laid = termination of employment, dismissal, unjust dismissal, lay off
layoff, layoffs = lay off, termination of employment, group termination
quit, quitting = resign, termination
worker, workers, staff = employee, worker
job, jobs, work = employment, work
paycheck, pay, paid, salary, wages = wages, remuneration, pay
overtime = overtime, hours of work
vacation, holidays = vacation, annual vacation, general holiday
stat holiday, statutory holiday = general holiday
sick leave, sick days, sick = medical leave, personal leave, sickness
maternity, paternity, parental = maternity leave, parental leave
harassment, bullying, bully = harassment, violence
discriminate, discriminated, racism, racist = discrimination, discriminatory practice
bankrupt, broke = bankruptcy, bankrupt, insolvent
debt, debts, owe, owing = debt, indebtedness, creditor
collector, collectors, collection agency = debt collection, collection
loan, loans, borrow, borrowing, lend = loan, credit, borrower, lender
loan shark, payday, interest rate = criminal rate, criminal interest rate, rate of interest, payday loan
credit card = credit card, credit agreement
bank, banks = bank, financial institution
bounced = dishonoured, insufficient funds
refund, refunds, return = refund, reimbursement, return
warranty, warranties, guarantee = warranty, guarantee
sue, suing, lawsuit = action, civil proceeding, damages
court = court, tribunal
lawyer, lawyers = counsel, barrister, solicitor, advocate
judge = judge, court
police, cop, cops = peace officer, police officer
arrest, arrested = arrest, detention
jail, prison = imprisonment, penitentiary
fine, fines, ticket, tickets, penalty, penalties = fine, penalty, contravention, administrative monetary penalty, offence
bail = judicial interim release, release order
criminal record, pardon = record suspension, criminal record
murder, kill, killing, killed = murder, homicide, manslaughter
beat, beating, punch, fight = assault, bodily harm
gun, guns, handgun = firearm, restricted firearm, prohibited firearm
drug, drugs, dope = controlled substance, drug
weed, pot = cannabis
blackmail = extortion
bribe, bribes, bribery = bribery, corrupt, foreign public official
money laundering, launder = laundering, proceeds of crime
tax, taxes = tax, income tax, excise tax
gst, hst = goods and services tax, excise tax act
writeoff, write = deduction, deductible
tariff, tariffs, customs = customs duties, tariff, duty
import, importing, imports = importation, import, customs
export, exporting = exportation, export
privacy, personal data, data breach = personal information, breach of security safeguards, privacy
hack, hacked, hacking, hacker = unauthorized use of computer, breach of security safeguards
copy, copying, pirate, piracy = copyright, infringement
brand, logo = trademark, trade name
invention, inventor = patent
monopoly, price fixing = conspiracy, abuse of dominance, competition
online, internet = electronic, internet
website, websites = internet, electronic
food label, labelling, labeling = labelling, label
safety = safety
trucker, truckers, truck driver = motor carrier, driver, commercial vehicle
logbook, logbooks, driving hours = hours of service, electronic logging device, daily log
uber, lyft, taxi, ridesharing, rideshare = taxi business, vehicle for hire, transportation
rent, renting, lease, leasing, rental = lease, rental, lessee
tow, towing = towing, tow
garage, mechanic, repair shop = repair, repairer
repair, repairs = repair
parts = parts, equipment, component
tire = tires
fuel, gas, gasoline, diesel = fuel, gasoline, petroleum
gas mileage, mileage = fuel consumption
flood, fire, storm = peril, loss, damage
dead, death, died = death, deceased
kid, kids = child, children, minor
senior, seniors, elderly = old age, seniors
immigrant, immigrants = immigration, permanent resident, foreign national
citizen, citizenship = citizenship
indigenous, native, first nation, first nations = indigenous peoples, indian, first nation, aboriginal
`
