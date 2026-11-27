package commercial

import (
	"math/big"
	"regexp"
	"strings"

	"integradoras/api/internal/httpapi/apitypes"
)

var quantityRe = regexp.MustCompile(`^[0-9]{1,11}(\.[0-9]{1,3})?$`)

// line é um item validado, com o total calculado pelo servidor (H9).
type line struct {
	description, quantity, unit string
	unitPriceCents, totalCents  int64
}

const maxUnitPriceCents = 100_000_000_000 // R$ 1 bilhão por unidade: limite do banco

// lineTotal = quantidade × preço, arredondado para o centavo com metade para cima (quantidades são positivas).
// Feito em inteiros grandes: a quantidade vira milésimos, sem ponto flutuante.
func lineTotal(quantity string, unitPriceCents int64) (int64, bool) {
	whole, frac, _ := strings.Cut(quantity, ".")
	frac = (frac + "000")[:3]
	milli, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok || milli.Sign() <= 0 {
		return 0, false
	}
	t := new(big.Int).Mul(milli, big.NewInt(unitPriceCents))
	t.Add(t, big.NewInt(500))
	t.Quo(t, big.NewInt(1000))
	if !t.IsInt64() {
		return 0, false
	}
	return t.Int64(), true
}

// validLines confere os itens na ordem recebida e devolve o subtotal.
func validLines(in []apitypes.ProposalLineInput) ([]line, int64, error) {
	if len(in) > 200 {
		return nil, 0, invalidError{"lines", "too_many"}
	}
	out := make([]line, 0, len(in))
	var subtotal int64
	for _, l := range in {
		desc, err := requiredText("lines.description", l.Description, 300)
		if err != nil {
			return nil, 0, err
		}
		unit, err := requiredText("lines.unit", l.Unit, 20)
		if err != nil {
			return nil, 0, err
		}
		if !quantityRe.MatchString(l.Quantity) {
			return nil, 0, invalidError{"lines.quantity", "invalid"}
		}
		if l.UnitPriceCents < 0 || l.UnitPriceCents > maxUnitPriceCents {
			return nil, 0, invalidError{"lines.unit_price_cents", "out_of_range"}
		}
		total, ok := lineTotal(l.Quantity, l.UnitPriceCents)
		if !ok {
			return nil, 0, invalidError{"lines.quantity", "invalid"}
		}
		subtotal += total
		if subtotal < 0 {
			return nil, 0, invalidError{"lines", "total_too_large"}
		}
		out = append(out, line{description: desc, quantity: l.Quantity, unit: unit, unitPriceCents: l.UnitPriceCents, totalCents: total})
	}
	return out, subtotal, nil
}
