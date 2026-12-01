-- A second cetirizine 10mg tablet (SCRUM-168), so the demo can show an
-- alternative: same molecule, strength and form, not prescription-only.
-- Generated from deploy/seed/medicines.csv.
INSERT INTO catalog_products (product_id, brand_name, generic_name, molecule_id, strength, dosage_form, pack_size, manufacturer, requires_prescription, controlled)
VALUES
    ('10000000-0000-4000-8000-000000000051', 'Cetirizine Film-Coated Tablets', 'Cetirizine', '20000000-0000-4000-8000-000000000004', '10mg', 'DOSAGE_FORM_TABLET', 10, 'Generic (demo data)', FALSE, FALSE)
ON CONFLICT (product_id) DO NOTHING;
