package main

import (
	"fmt"
	"math/big"
)

// arctanInv returns atan(1/x) * 10^digits as a fixed-point big.Int.
func arctanInv(x int64, unity *big.Int) *big.Int {
	sum := new(big.Int)
	xx := big.NewInt(x * x)
	term := new(big.Int).Div(unity, big.NewInt(x))
	for n := int64(1); term.Sign() != 0; n += 2 {
		t := new(big.Int).Div(term, big.NewInt(n))
		if (n/2)%2 == 0 {
			sum.Add(sum, t)
		} else {
			sum.Sub(sum, t)
		}
		term.Div(term, xx)
	}
	return sum
}

func main() {
	const digits, guard = 50, 10
	unity := new(big.Int).Exp(big.NewInt(10), big.NewInt(digits+guard), nil)
	pi := new(big.Int).Mul(big.NewInt(16), arctanInv(5, unity))
	pi.Sub(pi, new(big.Int).Mul(big.NewInt(4), arctanInv(239, unity)))
	pi.Div(pi, new(big.Int).Exp(big.NewInt(10), big.NewInt(guard), nil))
	s := pi.String()
	fmt.Printf("%s.%s\n", s[:1], s[1:])
}
