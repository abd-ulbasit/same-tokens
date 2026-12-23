package judge

// Price is what being safe costs in speed. The type is given by the design;
// the code that fills it in comes with the speed rules.
type Price struct {
	Normal, One      float64 // tokens per second, middle of four rounds
	Ratio, Low, High float64 // Normal / One: middle, lowest and highest of four pairs
	Code             Code
	Refused          string
}
