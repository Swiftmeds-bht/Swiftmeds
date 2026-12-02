package domain

import "testing"

// The portal's template adds a "medicine" column for people (SCRUM-167); the
// import ignores it, also when a name contains a comma or is left out.
func TestParseCSVIgnoresTheMedicineColumn(t *testing.T) {
	data := "product_id,quantity,price_chhertum,medicine\r\n" +
		"10000000-0000-4000-8000-000000000003,26,1260,Ibuprofen Tablets (400mg tablet)\r\n" +
		"10000000-0000-4000-8000-000000000046,27,,\"Vitamin C Tablets, 250mg\"\r\n" +
		"10000000-0000-4000-8000-000000000001,5,\r\n"

	parsed, err := ParseCSV([]byte(data))
	if err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	if !parsed.HasPriceColumn || len(parsed.Errors) != 0 || len(parsed.Rows) != 3 {
		t.Fatalf("parsed = %+v, want 3 rows with prices and no errors", parsed)
	}
	if parsed.Rows[0].Quantity != 26 || parsed.Rows[0].PriceChhertum == nil || *parsed.Rows[0].PriceChhertum != 1260 {
		t.Fatalf("row 2 = %+v, want 26 at 1260", parsed.Rows[0])
	}
	if parsed.Rows[1].PriceChhertum != nil || parsed.Rows[1].Quantity != 27 {
		t.Fatalf("row 3 = %+v, want 27 and no price", parsed.Rows[1])
	}

	withoutPrice, err := ParseCSV([]byte("product_id,quantity,medicine\nabc,1,Aspirin\n"))
	if err != nil || withoutPrice.HasPriceColumn || len(withoutPrice.Rows)+len(withoutPrice.Errors) != 1 {
		t.Fatalf("product_id,quantity,medicine: parsed = %+v, err = %v", withoutPrice, err)
	}

	if _, err := ParseCSV([]byte("product_id,medicine\nabc,Aspirin\n")); err == nil {
		t.Fatal("a header without quantity must still be refused")
	}
}
