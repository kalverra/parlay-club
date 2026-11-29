package analyzer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEstGroupDecNeverPaysMoreThanTheProduct(t *testing.T) {
	t.Parallel()

	product := 3.64
	cases := []struct {
		name       string
		fairJoint  float64
		legs       int
		holdPerLeg float64
	}{
		{name: "positive correlation", fairJoint: 0.30, legs: 2, holdPerLeg: 0.07},
		{name: "neutral correlation", fairJoint: 0.25, legs: 2, holdPerLeg: 0.07},
		{name: "negative correlation", fairJoint: 0.18, legs: 2, holdPerLeg: 0.07},
		{name: "three-leg stack", fairJoint: 0.14, legs: 3, holdPerLeg: 0.07},
		{name: "custom hold", fairJoint: 0.30, legs: 2, holdPerLeg: 0.10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := estGroupDec(product, tc.fairJoint, tc.legs, tc.holdPerLeg)
			assert.LessOrEqual(t, got, product)
			assert.Greater(t, got, 1.0)
		})
	}
}

func TestEstGroupDecSingleLegPaysItsDecimal(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 1.91, estGroupDec(1.91, 0.52, 1, 0.07), 1e-12)
	assert.InDelta(t, 1.91, estGroupDec(1.91, 0.52, 0, 0.07), 1e-12)
}

func TestEstGroupDecAppliesTheAssumedSGPHoldToACorrelatedStack(t *testing.T) {
	t.Parallel()

	// Two -110 legs with a correlated fair joint of 0.30: the book is assumed
	// to pay 0.865 / 0.30 for the pair, not the independent 3.64.
	got := estGroupDec(3.64, 0.30, 2, 0.07)
	hold := 1 - (1-0.07)*(1-0.07)
	assert.InDelta(t, (1-hold)/0.30, got, 1e-9)
	assert.Less(t, got, 3.64)
}

func TestEstGroupDecFallsBackToTheProductWhenTheCorrelatedPriceIsLonger(t *testing.T) {
	t.Parallel()

	// A negatively correlated pair has a longer fair price than the product,
	// so the book pays no more than the independent product.
	assert.InDelta(t, 3.64, estGroupDec(3.64, 0.18, 2, 0.07), 1e-12)
}

func TestEstGroupDecUsesTheDefaultHoldWhenUnset(t *testing.T) {
	t.Parallel()

	assert.InDelta(
		t,
		estGroupDec(3.64, 0.30, 2, 0.07),
		estGroupDec(3.64, 0.30, 2, 0),
		1e-12,
	)
}
