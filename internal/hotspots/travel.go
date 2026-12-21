package hotspots

// Travel between contracts, and the hiring halls' reduced maintenance.

// BVPerScale is the BV a Scale stands for (p. 21): a Scale 3 force fields up to 9,000 BV.
const BVPerScale = 3000

// ScaleFilled is the largest Scale a force of so much base BV fills (Clan Sea Fox prices its passage by it, p. 40: 10,000 BV fills Scale 3, not 4); at
// least 1.
func ScaleFilled(bv int) int { return max(bv/BVPerScale, 1) }

// SeaFoxService is one of Clan Sea Fox's passages between the regions (p. 40).
type SeaFoxService struct {
	Key, Name string
	Months    int // the passage's length
	PerScale  int // its cost, × the Scale the force fills
}

// SeaFox are the Sea Fox passages between Tybalt (or Hean) and Almotacen, both ways.
var SeaFox = []SeaFoxService{{Key: "standard", Name: "Standard", Months: 6, PerScale: 500}, {Key: "express", Name: "Express", Months: 3, PerScale: 2500}}

// SeaFoxByKey is the passage of a key, if there is one.
func SeaFoxByKey(key string) (SeaFoxService, bool) {
	for _, s := range SeaFox {
		if s.Key == key {
			return s, true
		}
	}
	return SeaFoxService{}, false
}

// Reduced maintenance at a hiring hall (Draconis Reach p. 69, which supersedes Hinterlands' 50 SP): while at a hall and not under contract, a month's
// maintenance is a flat 100 SP, whatever the Scale, for up to 6 months; the allowance comes back once the command has paid standard maintenance 3 months in
// a row.
const (
	HallMaintenance       = 100
	HallMaintenanceMonths = 6
	HallMaintenanceReset  = 3
)

// HallAllowance is a command's reduced maintenance at the halls: the months of it used and the months of standard maintenance paid in a row since.
type HallAllowance struct{ Used, Standard int }

// Left is how many months of reduced maintenance the command has left.
func (a HallAllowance) Left() int { return max(HallMaintenanceMonths-a.Used, 0) }

// Month is a month's maintenance at a Scale, reduced if the command spends it waiting at a hall with some allowance left, and counts it.
func (a *HallAllowance) Month(scale int, atHall bool) int {
	if atHall && a.Left() > 0 {
		a.Used++
		a.Standard = 0
		return HallMaintenance
	}
	a.Standard++
	if a.Standard >= HallMaintenanceReset {
		a.Used = 0
	}
	return Maintenance(scale)
}

// Peek is what the next month's maintenance would be, without counting it.
func (a HallAllowance) Peek(scale int, atHall bool) int { return a.Month(scale, atHall) }
