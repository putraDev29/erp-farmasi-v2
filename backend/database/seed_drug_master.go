package database

import (
	"math"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Master obat contoh: obat umum apotek / PBF lengkap dengan golongan, satuan kemasan & harga.
// Idempoten: item dengan kode yang sudah ada di unit tersebut dilewati.

type seedPack struct {
	Unit string  // kode satuan kemasan
	Mult float64 // isi dalam satuan dasar
}

type seedDrug struct {
	Code, Name, Class, Category, Maker, BaseUnit string
	Packs                                        []seedPack
	BuyPrice                                     float64 // harga beli per satuan dasar
}

var seedDrugUnits = [][2]string{
	{"TAB", "Tablet"}, {"KPL", "Kaplet"}, {"KAP", "Kapsul"}, {"STRIP", "Strip"}, {"BLS", "Blister"},
	{"BOX", "Box"}, {"BTL", "Botol"}, {"TUBE", "Tube"}, {"SACH", "Sachet"}, {"PCS", "Pcs"}, {"DUS", "Dus"},
}

var seedDrugCategories = [][2]string{
	{"ANALG", "Analgesik & Antipiretik"}, {"ANTIB", "Antibiotik"}, {"KARDIO", "Kardiovaskular"},
	{"DIAB", "Antidiabetes"}, {"CERNA", "Saluran Cerna"}, {"NAFAS", "Saluran Napas & Alergi"},
	{"VIT", "Vitamin & Suplemen"}, {"TOPI", "Obat Luar / Topikal"}, {"MATA", "Obat Mata"},
	{"KORT", "Kortikosteroid"}, {"PSIKO", "Psikotropika & Narkotika"}, {"ALKES", "Alat Kesehatan"},
}

var seedDrugMakers = [][2]string{
	{"KF", "Kimia Farma"}, {"IF", "Indofarma"}, {"SANBE", "Sanbe Farma"}, {"KALBE", "Kalbe Farma"},
	{"DEXA", "Dexa Medica"}, {"NOVELL", "Novell Pharmaceutical"}, {"HEXPH", "Hexpharm Jaya"},
	{"BERNO", "Bernofarm"}, {"COMBI", "Combiphar"}, {"TEMPO", "Tempo Scan Pacific"}, {"KONIM", "Konimex"},
	{"PHAPR", "Phapros"}, {"INTER", "Interbat"}, {"MERSI", "Mersifarma"}, {"SOHO", "SOHO Global Health"},
	{"MUNDI", "Mundipharma"}, {"ONEMED", "OneMed"}, {"BEIER", "Beiersdorf"}, {"ACTA", "Actavis"},
}

var seedDrugs = []seedDrug{
	// Analgesik & antipiretik
	{"OBT-0001", "Paracetamol 500 mg Tablet", "OBAT_BEBAS", "ANALG", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 250},
	{"OBT-0002", "Sanmol 500 mg Tablet", "OBAT_BEBAS", "ANALG", "SANBE", "TAB", []seedPack{{"STRIP", 4}, {"BOX", 80}}, 550},
	{"OBT-0003", "Sanmol Sirup 60 ml", "OBAT_BEBAS", "ANALG", "SANBE", "BTL", nil, 17500},
	{"OBT-0004", "Bodrex Tablet", "OBAT_BEBAS", "ANALG", "TEMPO", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 200}}, 450},
	{"OBT-0005", "Ibuprofen 400 mg Tablet", "OBAT_BEBAS_TERBATAS", "ANALG", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 350},
	{"OBT-0006", "Asam Mefenamat 500 mg Kaplet", "OBAT_KERAS", "ANALG", "HEXPH", "KPL", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-0007", "Natrium Diklofenak 50 mg Tablet", "OBAT_KERAS", "ANALG", "NOVELL", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 400},
	{"OBT-0008", "Meloxicam 15 mg Tablet", "OBAT_KERAS", "ANALG", "DEXA", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 650},
	// Antibiotik
	{"OBT-0101", "Amoxicillin 500 mg Kapsul", "OBAT_KERAS", "ANTIB", "KF", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 600},
	{"OBT-0102", "Amoxicillin Sirup Kering 125 mg/5 ml 60 ml", "OBAT_KERAS", "ANTIB", "IF", "BTL", nil, 6500},
	{"OBT-0103", "Cefadroxil 500 mg Kapsul", "OBAT_KERAS", "ANTIB", "HEXPH", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 1500},
	{"OBT-0104", "Cefixime 100 mg Kapsul", "OBAT_KERAS", "ANTIB", "DEXA", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 2800},
	{"OBT-0105", "Ciprofloxacin 500 mg Tablet", "OBAT_KERAS", "ANTIB", "NOVELL", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 900},
	{"OBT-0106", "Azithromycin 500 mg Tablet", "OBAT_KERAS", "ANTIB", "KALBE", "TAB", []seedPack{{"STRIP", 3}, {"BOX", 30}}, 5500},
	{"OBT-0107", "Cotrimoxazole 480 mg Tablet", "OBAT_KERAS", "ANTIB", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-0108", "Metronidazole 500 mg Tablet", "OBAT_KERAS", "ANTIB", "BERNO", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 350},
	// Kardiovaskular
	{"OBT-0201", "Amlodipine 5 mg Tablet", "OBAT_KERAS", "KARDIO", "HEXPH", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 200},
	{"OBT-0202", "Amlodipine 10 mg Tablet", "OBAT_KERAS", "KARDIO", "HEXPH", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-0203", "Captopril 25 mg Tablet", "OBAT_KERAS", "KARDIO", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 150},
	{"OBT-0204", "Bisoprolol 5 mg Tablet", "OBAT_KERAS", "KARDIO", "DEXA", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 900},
	{"OBT-0205", "Candesartan 8 mg Tablet", "OBAT_KERAS", "KARDIO", "NOVELL", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 1500},
	{"OBT-0206", "Simvastatin 20 mg Tablet", "OBAT_KERAS", "KARDIO", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 400},
	{"OBT-0207", "Atorvastatin 20 mg Tablet", "OBAT_KERAS", "KARDIO", "DEXA", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 1200},
	{"OBT-0208", "Furosemide 40 mg Tablet", "OBAT_KERAS", "KARDIO", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 150},
	// Antidiabetes
	{"OBT-0301", "Metformin 500 mg Tablet", "OBAT_KERAS", "DIAB", "HEXPH", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 200},
	{"OBT-0302", "Glimepiride 2 mg Tablet", "OBAT_KERAS", "DIAB", "DEXA", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 50}}, 600},
	{"OBT-0303", "Glibenclamide 5 mg Tablet", "OBAT_KERAS", "DIAB", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 150},
	// Saluran cerna
	{"OBT-0401", "Antasida DOEN Tablet Kunyah", "OBAT_BEBAS", "CERNA", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 100},
	{"OBT-0402", "Mylanta Cair 150 ml", "OBAT_BEBAS", "CERNA", "COMBI", "BTL", nil, 22000},
	{"OBT-0403", "Omeprazole 20 mg Kapsul", "OBAT_KERAS", "CERNA", "HEXPH", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 500},
	{"OBT-0404", "Lansoprazole 30 mg Kapsul", "OBAT_KERAS", "CERNA", "NOVELL", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 900},
	{"OBT-0405", "Domperidone 10 mg Tablet", "OBAT_KERAS", "CERNA", "BERNO", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 350},
	{"OBT-0406", "Loperamide 2 mg Tablet", "OBAT_BEBAS_TERBATAS", "CERNA", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-0407", "Oralit 200 ml Sachet", "OBAT_BEBAS", "CERNA", "KF", "SACH", []seedPack{{"BOX", 10}}, 900},
	// Saluran napas & alergi
	{"OBT-0501", "Cetirizine 10 mg Tablet", "OBAT_KERAS", "NAFAS", "HEXPH", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 250},
	{"OBT-0502", "Loratadine 10 mg Tablet", "OBAT_KERAS", "NAFAS", "NOVELL", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 400},
	{"OBT-0503", "CTM 4 mg Tablet", "OBAT_BEBAS_TERBATAS", "NAFAS", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 1000}}, 60},
	{"OBT-0504", "Ambroxol 30 mg Tablet", "OBAT_KERAS", "NAFAS", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 200},
	{"OBT-0505", "Salbutamol 4 mg Tablet", "OBAT_KERAS", "NAFAS", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 120},
	{"OBT-0506", "Dextromethorphan 15 mg Tablet", "OBAT_BEBAS_TERBATAS", "NAFAS", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 120},
	{"OBT-0507", "OBH Combi Batuk Berdahak 100 ml", "OBAT_BEBAS_TERBATAS", "NAFAS", "COMBI", "BTL", nil, 15000},
	{"OBT-0508", "Tremenza Tablet (Pseudoefedrin)", "PREKURSOR", "NAFAS", "SOHO", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 900},
	// Vitamin & suplemen
	{"OBT-0601", "Vitamin C 500 mg Tablet", "OBAT_BEBAS", "VIT", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-0602", "Becom-C Kaplet", "OBAT_BEBAS", "VIT", "KONIM", "KPL", []seedPack{{"STRIP", 4}, {"BOX", 100}}, 2000},
	{"OBT-0603", "Sangobion Kapsul", "OBAT_BEBAS", "VIT", "MERSI", "KAP", []seedPack{{"STRIP", 4}, {"BOX", 100}}, 1800},
	{"OBT-0604", "Kalsium Laktat 500 mg Tablet", "OBAT_BEBAS", "VIT", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 80},
	{"OBT-0605", "Imboost Force Tablet", "OBAT_BEBAS", "VIT", "SOHO", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 30}}, 4000},
	// Topikal & mata
	{"OBT-0701", "Povidone Iodine 10% 30 ml", "OBAT_BEBAS", "TOPI", "MUNDI", "BTL", nil, 18000},
	{"OBT-0702", "Hydrocortisone Krim 2,5% 5 g", "OBAT_KERAS", "TOPI", "KF", "TUBE", nil, 4000},
	{"OBT-0703", "Gentamicin Salep Kulit 0,1% 5 g", "OBAT_KERAS", "TOPI", "IF", "TUBE", nil, 3500},
	{"OBT-0704", "Miconazole Krim 2% 10 g", "OBAT_BEBAS_TERBATAS", "TOPI", "KF", "TUBE", nil, 5000},
	{"OBT-0705", "Bioplacenton Gel 15 g", "OBAT_KERAS", "TOPI", "KALBE", "TUBE", nil, 22000},
	{"OBT-0801", "Insto Regular Tetes Mata 7,5 ml", "OBAT_BEBAS_TERBATAS", "MATA", "COMBI", "BTL", nil, 12000},
	{"OBT-0802", "Chloramphenicol Tetes Mata 0,5% 5 ml", "OBAT_KERAS", "MATA", "KF", "BTL", nil, 9000},
	// Kortikosteroid
	{"OBT-0901", "Dexamethasone 0,5 mg Tablet", "OBAT_KERAS", "KORT", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 60},
	{"OBT-0902", "Methylprednisolone 4 mg Tablet", "OBAT_KERAS", "KORT", "HEXPH", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 400},
	// Psikotropika, narkotika & OOT (laporan khusus)
	{"OBT-1001", "Alprazolam 0,5 mg Tablet", "PSIKOTROPIKA", "PSIKO", "DEXA", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 1200},
	{"OBT-1002", "Diazepam 2 mg Tablet", "PSIKOTROPIKA", "PSIKO", "IF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 300},
	{"OBT-1003", "Codeine 10 mg Tablet", "NARKOTIKA", "PSIKO", "KF", "TAB", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 1500},
	{"OBT-1004", "Tramadol 50 mg Kapsul", "OOT", "PSIKO", "PHAPR", "KAP", []seedPack{{"STRIP", 10}, {"BOX", 100}}, 600},
	// Alat kesehatan
	{"ALK-0001", "Masker Medis 3 Ply", "ALKES", "ALKES", "ONEMED", "PCS", []seedPack{{"BOX", 50}}, 600},
	{"ALK-0002", "Spuit 3 ml", "ALKES", "ALKES", "ONEMED", "PCS", []seedPack{{"BOX", 100}}, 1500},
	{"ALK-0003", "Kasa Steril 16 x 16 cm", "ALKES", "ALKES", "ONEMED", "PCS", []seedPack{{"BOX", 10}}, 2500},
	{"ALK-0004", "Plester Luka (Isi 1)", "ALKES", "ALKES", "BEIER", "PCS", []seedPack{{"BOX", 100}}, 500},
	{"ALK-0005", "Termometer Digital", "ALKES", "ALKES", "ONEMED", "PCS", nil, 25000},
	{"ALK-0006", "Test Pack Kehamilan", "ALKES", "ALKES", "ONEMED", "PCS", nil, 4000},
}

// markupFor: margin jual standar per golongan.
func markupFor(class string) float64 {
	switch class {
	case "OBAT_BEBAS", "OBAT_BEBAS_TERBATAS":
		return 20
	case "ALKES":
		return 30
	default:
		return 25
	}
}

func roundUp100(v float64) float64 {
	return math.Ceil(v/100) * 100
}

// SeedDrugMaster mengisi master obat contoh ke satu unit usaha. Mengembalikan jumlah item baru.
func SeedDrugMaster(db *gorm.DB, companyID uuid.UUID) (int, error) {
	unitIDs := map[string]uuid.UUID{}
	for _, u := range seedDrugUnits {
		var unit models.Unit
		if err := db.Where("company_id = ? AND UPPER(code) = ?", companyID, u[0]).First(&unit).Error; err != nil {
			unit = models.Unit{CompanyID: companyID, Code: u[0], Name: u[1]}
			if err := db.Create(&unit).Error; err != nil {
				return 0, err
			}
		}
		unitIDs[u[0]] = unit.ID
	}
	catIDs := map[string]uuid.UUID{}
	for _, cg := range seedDrugCategories {
		var cat models.Category
		if err := db.Where("company_id = ? AND UPPER(code) = ?", companyID, cg[0]).First(&cat).Error; err != nil {
			cat = models.Category{CompanyID: companyID, Code: cg[0], Name: cg[1]}
			if err := db.Create(&cat).Error; err != nil {
				return 0, err
			}
		}
		catIDs[cg[0]] = cat.ID
	}
	brandIDs := map[string]uuid.UUID{}
	for _, b := range seedDrugMakers {
		var brand models.Brand
		if err := db.Where("company_id = ? AND UPPER(code) = ?", companyID, b[0]).First(&brand).Error; err != nil {
			brand = models.Brand{CompanyID: companyID, Code: b[0], Name: b[1]}
			if err := db.Create(&brand).Error; err != nil {
				return 0, err
			}
		}
		brandIDs[b[0]] = brand.ID
	}

	created := 0
	for _, d := range seedDrugs {
		var n int64
		db.Model(&models.Product{}).Where("company_id = ? AND code = ?", companyID, d.Code).Count(&n)
		if n > 0 {
			continue
		}
		markup := markupFor(d.Class)
		sell := roundUp100(d.BuyPrice * (1 + markup/100))
		baseUnit := unitIDs[d.BaseUnit]
		catID, brandID := catIDs[d.Category], brandIDs[d.Maker]
		pricingType := "SATU_HARGA"
		if len(d.Packs) > 0 {
			pricingType = "SATUAN"
		}
		channel := "ALL"
		if d.Class == "NARKOTIKA" || d.Class == "PSIKOTROPIKA" {
			channel = "APOTEK_ONLY"
		}
		p := models.Product{
			CompanyID: companyID, Code: d.Code, Name: d.Name, Type: "BARANG",
			CategoryID: &catID, BrandID: &brandID, BaseUnitID: &baseUnit,
			SalesStatus: "MASIH_DIJUAL", IsActive: true, MinStock: 10,
			DistributionChannel: channel, IsSoldInPharmacy: true, DrugClassification: d.Class,
			StorageLocation: "Suhu ruang (< 30°C), terlindung dari cahaya",
			PricingType:     pricingType, PurchasePrice: d.BuyPrice, MarkupPercent: markup, SellingPrice: sell,
			ItemCondition: "BARU", TaxType: "NON_PAJAK",
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&p).Error; err != nil {
				return err
			}
			prices := []models.ProductPrice{{ProductID: p.ID, UnitID: baseUnit, PriceType: pricingType, TierIndex: 1, MinQty: 1, MarkupPercent: markup, Price: sell}}
			for _, pk := range d.Packs {
				packBuy := d.BuyPrice * pk.Mult
				packSell := roundUp100(packBuy * (1 + (markup-5)/100)) // kemasan besar sedikit lebih murah
				conv := models.UnitConversion{
					ProductID: p.ID, FromUnitID: unitIDs[pk.Unit], ToUnitID: baseUnit, Multiplier: pk.Mult,
					PurchasePrice: packBuy, MarkupPercent: markup - 5, SellingPrice: packSell,
				}
				if err := tx.Create(&conv).Error; err != nil {
					return err
				}
				prices = append(prices, models.ProductPrice{ProductID: p.ID, UnitID: unitIDs[pk.Unit], PriceType: pricingType, TierIndex: 1, MinQty: 1, MarkupPercent: markup - 5, Price: packSell})
			}
			return tx.Create(&prices).Error
		})
		if err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}
