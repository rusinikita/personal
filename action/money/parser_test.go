package money

import "testing"

func TestInferCategory_MCCFallback(t *testing.T) {
	cases := []struct {
		description string
		want        string
	}{
		{"ME 5411 VOLI 83", "groceries"},
		{"ME 5812 KAFANA BAR", "food/restaurant"},
		{"ME 5813 COFFEE 60", "food/bar"},
		{"ME 5912 APOTEKA", "health/pharmacy"},
		{"ME 9999 UNKNOWN MERCHANT", "travel/montenegro"}, // unmapped MCC falls back to country catch-all
		{"XX 9999 UNKNOWN MERCHANT", ""},                  // unmapped MCC, unmapped country: no guess
	}
	for _, c := range cases {
		got := InferCategory("", c.description)
		if got != c.want {
			t.Errorf("InferCategory(%q) = %q, want %q", c.description, got, c.want)
		}
	}
}

func TestInferCategory_ExplicitRuleBeatsMCC(t *testing.T) {
	// "anthropic" must win over any MCC in the same description.
	got := InferCategory("", "US 5734 ANTHROPIC CLAUDE")
	if got != "services/ai" {
		t.Errorf("InferCategory() = %q, want services/ai", got)
	}
}

func TestInferCategory_NoFalseSubstringMatch(t *testing.T) {
	// Regression: "astry" (Sri Lankan hotel) used to match inside "COOKASTRY".
	got := InferCategory("", "COOKASTRY LIMITED")
	if got == "travel/hotel" {
		t.Errorf("InferCategory(%q) = %q, want anything but travel/hotel", "COOKASTRY LIMITED", got)
	}
}

func TestRecognizeMerchant_StripsCountryMCCPrefix(t *testing.T) {
	got := RecognizeMerchant("ME 5411 VOLI 83")
	if got != "VOLI 83" {
		t.Errorf("RecognizeMerchant() = %q, want %q", got, "VOLI 83")
	}
}

func TestInferCategoryByCountry_AnchoredNotSubstring(t *testing.T) {
	// A substring-based "ge " country match would misfire on ordinary words
	// like "SAUSAGE FEE" or "COLLEGE FEE" — the country code must only be
	// recognized as a genuine leading prefix.
	cases := []string{"SAUSAGE FEE", "COLLEGE FEE", "BAGGAGE FEE"}
	for _, desc := range cases {
		if got := InferCategory("", desc); got == "travel/georgia" {
			t.Errorf("InferCategory(%q) = %q, want anything but travel/georgia", desc, got)
		}
	}
}

func TestInferCategoryByCountry_KnownPrefix(t *testing.T) {
	got := InferCategory("", "JP 9999 UNKNOWN SHOP")
	if got != "travel/japan" {
		t.Errorf("InferCategory() = %q, want travel/japan", got)
	}
}

func TestInferCategory_RetunedRules(t *testing.T) {
	cases := []struct {
		description string
		want        string
	}{
		{"HARU RAMEN PURCHASE CY Card 4***1255 2026-04-06 13.80 EUR Auth 390992", "food/restaurant"},
		{"Astry PURCHASE CY Card 4***1255 2025-07-29 18.00 EUR Auth 326442", "travel/hotel"},
		{"WHAT'S UP STORES PURCHASE CY Card 4***1255 2026-02-12 14.50 EUR", "shopping/misc"},
		{"CHRISTAKIS PAREKKLISIOTIS PURCHASE CY Card 4***1255 2025-09-11 3.05 EUR", "food/market"},
		{"NextbikeCy Ltd. PURCHASE CY Card 4***1255 2025-06-20 2.50 EUR", "transport/bicyclesharing"},
		{"CYTA BILLS PURCHASE CY Card 4***1255 2026-04-16 43.99 EUR", "housing/utilities"},
		{"R.A.M .OIL GLASTONOS PURCHASE CY Card 4***1255 2025-09-13 5.50 EUR", "transport/fuel"},
		{"1Bank - Credit Advice Rusin Nikita tickets", "income/reimbursement"},
		{"IBU-Maintenance Fees", "finance/bank-fees"},
		{"Transfer to ANDREAS ANTONIOU", "transfer/personal"},
		{"Transfer to VALENTYN KORNIIKO", "entertainment/meetups"},
		{"Transfer to MARIA SOFOKLEOUS", "education/driving"},
		{"Transfer from ANDREI VASHCHENKO", "income/transfer"},
	}
	for _, c := range cases {
		got := InferCategory(RecognizeMerchant(c.description), c.description)
		if got != c.want {
			t.Errorf("InferCategory(%q) = %q, want %q", c.description, got, c.want)
		}
	}
}

func TestInferCategoryByCountry_SkipsDomesticPurchase(t *testing.T) {
	// Domestic Bank of Cyprus purchases start with the merchant name, whose
	// first word can look like a country code.
	cases := []string{
		"LA PHARM PURCHASE CY Card 4***1255 2026-03-10 18.30 EUR",
		"TO THEATRAKI CAFE-SNACK PURCHASE CY Card 4***1255 2025-07-07 8.00 EUR",
		"DR PARASKEVA PARASKEAS PURCHASE CY Card 4***1255 2025-06-05 450.00 EUR",
	}
	for _, desc := range cases {
		if got := inferCategoryByCountry(desc); got != "" {
			t.Errorf("inferCategoryByCountry(%q) = %q, want no travel fallback", desc, got)
		}
	}
	if got := inferCategoryByCountry("LK Hungry Monkey PURCHASE Card 4***1255 2025-02-27 6100.00 LKR"); got != "travel/srilanka" {
		t.Errorf("foreign purchase: got %q, want travel/srilanka", got)
	}
}

func TestInferTypeOverride_ATMCashKeepsDefaultType(t *testing.T) {
	if got := InferTypeOverride("ATM Cash Withdrawal 2026-02-28 Card 4***1255 ATM335-2"); got != "" {
		t.Errorf("InferTypeOverride(ATM) = %q, want no override", got)
	}
	if got := InferTypeOverride("Top-up by *1255"); got != "transfer" {
		t.Errorf("InferTypeOverride(top-up) = %q, want transfer", got)
	}
}
