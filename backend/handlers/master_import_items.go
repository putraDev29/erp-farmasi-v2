package handlers

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

// Impor item: satu item bisa terdiri dari beberapa baris (satu baris per satuan).

type importTier struct{ qty, price, markup float64 }

type importUnit struct {
	id      uuid.UUID
	name    string
	mult    float64
	conv    *models.UnitConversion // nil = satuan terkecil
	isNew   bool
	dirty   bool // harga beli / jual berubah
	buy     float64
	barcode string
	tiers   map[int]importTier
}

type importItemGroup struct {
	code, name string
	lines      []importLine
}

func groupImportItems(lines []importLine, multi bool) []*importItemGroup {
	var out []*importItemGroup
	byKey := map[string]*importItemGroup{}
	var prev *importItemGroup
	for _, l := range lines {
		code, name := l.text("Code"), l.text("Name")
		if isAutoCode(code) {
			code = ""
		}
		g := prev
		if !(multi && prev != nil && code == "" && (name == "" || importKey(name) == importKey(prev.name))) {
			k := "c:" + importKey(code)
			if code == "" {
				k = "n:" + importKey(name)
			}
			if g = byKey[k]; g == nil || (code == "" && name == "") {
				g = &importItemGroup{code: code, name: name}
				byKey[k] = g
				out = append(out, g)
			}
		}
		if g.name == "" {
			g.name = name
		}
		g.lines = append(g.lines, l)
		prev = g
	}
	return out
}

func importMarkup(buy, sell float64) float64 {
	if buy <= 0 || sell <= 0 {
		return 0
	}
	if m := round2((sell - buy) / buy * 100); math.Abs(m) < 99999 { // numeric(7,2)
		return m
	}
	return 0
}

func importItems(r *importRun, lines []importLine) error {
	if err := r.loadRecords(&models.Product{}); err != nil {
		return err
	}
	// Pemilik barcode: satuan terkecil di products, satuan lain di unit_conversions
	barcodes := map[string]string{}
	var bc []struct{ Barcode, Owner, Name string }
	if err := r.tx.Raw(`SELECT barcode, p.id || '|' || COALESCE(p.base_unit_id::text, '') AS owner, name FROM products p
		WHERE company_id = ? AND deleted_at IS NULL AND COALESCE(TRIM(barcode), '') <> ''
		UNION ALL SELECT uc.barcode, p.id || '|' || uc.from_unit_id, p.name FROM unit_conversions uc JOIN products p ON p.id = uc.product_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND uc.deleted_at IS NULL AND COALESCE(TRIM(uc.barcode), '') <> ''`,
		r.companyID, r.companyID).Scan(&bc).Error; err != nil {
		return err
	}
	owners := map[string]string{}
	for _, b := range bc {
		barcodes[importKey(b.Barcode)], owners[b.Owner] = b.Owner, b.Name
	}

	groups := groupImportItems(lines, r.kind.pricing != "SATU_HARGA")
	if len(groups) > maxImportRecords {
		return docErr(fmt.Sprintf("Sheet ini berisi lebih dari %d item", maxImportRecords))
	}
	for _, g := range groups {
		res := importResult{Line: g.lines[0].n, Code: g.code, Name: g.name}
		r.inRecord(&res, func() error { return r.importItem(g, &res, barcodes, owners) })
		r.results = append(r.results, res)
	}
	return nil
}

func (r *importRun) importItem(g *importItemGroup, res *importResult, barcodes, owners map[string]string) error {
	multi := r.kind.pricing != "SATU_HARGA"
	var errs []string
	for _, l := range g.lines {
		if l.err != nil {
			if len(g.lines) > 1 {
				errs = append(errs, fmt.Sprintf("baris %d %s", l.n, l.err))
			} else {
				errs = append(errs, l.err.Error())
			}
		}
		if n := l.text("Name"); n != "" && importKey(n) != importKey(g.name) {
			errs = append(errs, fmt.Sprintf("baris %d berkode sama tetapi namanya berbeda (%s)", l.n, n))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	if g.code == "" && g.name == "" {
		return errors.New("nama item wajib diisi")
	}
	if !multi && len(g.lines) > 1 {
		return fmt.Errorf("item yang sama ditulis lagi di baris %d", g.lines[1].n)
	}
	found, err := r.find(g.code, g.name)
	if err != nil {
		return err
	}
	var p models.Product
	if found != nil {
		if first, dup := r.done[found.ID]; dup {
			return fmt.Errorf("sama dengan item di baris %d", first)
		}
		r.done[found.ID] = res.Line
		res.Code = found.Code
		if res.Name == "" {
			res.Name = found.Name
		}
		if !r.update {
			res.Status, res.Message = impSkip, "Sudah ada, tidak diubah"
			if g.name != "" && importKey(found.Name) != importKey(g.name) {
				res.Notes = append(res.Notes, "Nama di sistem: "+found.Name)
			}
			return nil
		}
		if err := r.tx.Where("id = ? AND company_id = ?", found.ID, r.companyID).Preload("Conversions").Preload("Prices").First(&p).Error; err != nil {
			return err
		}
	} else {
		if g.name == "" {
			return errors.New("nama item wajib diisi")
		}
		if same := r.byName[importKey(g.name)]; len(same) > 0 {
			res.Notes = append(res.Notes, "Nama yang sama sudah ada dengan kode "+same[0].Code)
		}
		p.ID, p.CompanyID, p.Code, p.IsActive = uuid.New(), r.companyID, g.code, true
		p.Type, p.PricingType, p.DistributionChannel, p.IsSoldInPharmacy = "BARANG", r.kind.pricing, "ALL", true
		if p.Code == "" {
			p.Code = r.nextCode()
		}
		res.Code = p.Code
	}

	// Data item: nilai pertama yang terisi di antara baris-barisnya
	val := func(key string) (interface{}, bool) {
		for _, l := range g.lines {
			if v, ok := l.vals[key]; ok {
				return v, true
			}
		}
		return nil, false
	}
	var changes, fields []string
	pv := reflect.ValueOf(&p).Elem()
	for i := range r.kind.cols {
		col := &r.kind.cols[i]
		v, ok := val(col.Key)
		if !ok {
			if col.Need && !col.Special && found == nil {
				if col.Key == "Weight" && r.noWeight {
					res.Notes = append(res.Notes, "Berat belum diisi (migrasi), lengkapi di Master Item > Berat")
					continue
				}
				return fmt.Errorf("%s wajib diisi untuk item baru", col.Header)
			}
			continue
		}
		if col.Special {
			continue
		}
		if col.Key == "Weight" && v.(float64) <= 0 {
			return errors.New("Berat (gram) harus lebih dari 0")
		}
		if ch := setImportField(pv, col, v); ch != "" {
			changes, fields = append(changes, ch), append(fields, col.Key)
		}
	}
	if contains(fields, "Notes") { // form item memakai satu isian Keterangan untuk catatan dan deskripsi
		p.Description = p.Notes
		fields = append(fields, "Description")
	}
	if sold := p.DistributionChannel != "PBF_ONLY"; contains(fields, "DistributionChannel") && sold != p.IsSoldInPharmacy {
		p.IsSoldInPharmacy = sold
		fields = append(fields, "IsSoldInPharmacy")
	}
	for _, x := range []struct {
		key, field, label string
		to                **uuid.UUID
	}{{"category", "CategoryID", "Jenis", &p.CategoryID}, {"brand", "BrandID", "Merek", &p.BrandID}, {"supplier", "SupplierID", "Supplier", &p.SupplierID}} {
		v, ok := val(x.key)
		if !ok {
			continue
		}
		id, err := r.ref(x.key, v.(string))
		if err != nil {
			return err
		}
		if !sameUUID(*x.to, id) {
			changes, fields = append(changes, importChange(x.label, r.refName(x.key, *x.to), v.(string))), append(fields, x.field)
			*x.to = id
		}
	}

	units, ch, err := r.importItemUnits(g, &p, found == nil)
	if err != nil {
		return err
	}
	changes = append(changes, ch...)
	base := units[0]

	// Barcode tidak boleh dipakai item / satuan lain
	pending := map[string]string{}
	for _, u := range units {
		old := p.Barcode
		if u.conv != nil {
			old = u.conv.Barcode
		}
		if u.barcode == "" && u.conv == nil && strings.TrimSpace(old) == "" && !r.noCodeBC {
			u.barcode = p.Code
		}
		if u.barcode == "" || importKey(u.barcode) == importKey(old) {
			u.barcode = old
			continue
		}
		k, me := importKey(u.barcode), p.ID.String()+"|"+u.id.String()
		if o, used := barcodes[k]; used && o != me {
			return fmt.Errorf("barcode %s sudah dipakai %s", u.barcode, owners[o])
		}
		if _, used := pending[k]; used {
			return fmt.Errorf("barcode %s dipakai dua satuan", u.barcode)
		}
		pending[k] = me
		if found != nil && !u.isNew {
			changes = append(changes, importChange("Barcode "+u.name, old, u.barcode))
		}
	}

	if base.tiers[1].price <= 0 {
		res.Notes = append(res.Notes, "Harga jual belum diisi")
	}
	for _, u := range units {
		if t := u.tiers[1].price; u.dirty && t > 0 && t < u.buy {
			res.Notes = append(res.Notes, fmt.Sprintf("Harga jual %s di bawah harga beli", u.name))
		}
	}

	res.Name = p.Name
	if found != nil && len(changes) == 0 {
		res.Status = impSame
		return nil
	}
	if err := r.saveImportItem(&p, units, fields, found == nil); err != nil {
		return err
	}
	for k, o := range pending {
		barcodes[k], owners[o] = o, p.Name
	}
	res.Status = impNew
	if found != nil {
		res.Status, res.Message = impEdit, strings.Join(changes, "; ")
	} else {
		r.done[p.ID] = res.Line
		r.index(importRecord{ID: p.ID, Code: p.Code, Name: p.Name})
	}
	return nil
}

// importItemUnits menggabungkan satuan & harga yang tersimpan dengan isi file. Elemen pertama = satuan terkecil.
func (r *importRun) importItemUnits(g *importItemGroup, p *models.Product, isNew bool) (units []*importUnit, changes []string, err error) {
	kind := r.kind.pricing
	was := p.PricingType
	if was == "" {
		was = "SATU_HARGA"
	}
	if !isNew && was != kind && was != "SATU_HARGA" {
		return nil, nil, fmt.Errorf("item ini memakai jenis harga %s; pakai impor jenis harga yang sama supaya daftar harganya tidak hilang", was)
	}
	unitName := func(id uuid.UUID) string { return r.refName("unit", &id) }
	load := func(u *importUnit, sell, markup float64) *importUnit {
		u.name, u.tiers = unitName(u.id), map[int]importTier{}
		for _, x := range p.Prices {
			if x.UnitID == u.id && x.CustomerGroupID == nil && x.PriceType == kind {
				u.tiers[x.TierIndex] = importTier{x.MinQty, x.Price, x.MarkupPercent}
			}
		}
		if _, ok := u.tiers[1]; !ok && sell > 0 {
			u.tiers[1] = importTier{1, sell, markup}
		}
		u.dirty = was != kind // jenis harga naik dari Satu Harga: daftar harganya ditulis ulang
		return u
	}
	var base *importUnit
	byID := map[uuid.UUID]*importUnit{}
	if !isNew && p.BaseUnitID != nil {
		base = load(&importUnit{id: *p.BaseUnitID, mult: 1, buy: p.PurchasePrice}, p.SellingPrice, p.MarkupPercent)
		byID[base.id], units = base, append(units, base)
		for i := range p.Conversions {
			cv := &p.Conversions[i]
			if byID[cv.FromUnitID] != nil {
				continue
			}
			u := load(&importUnit{id: cv.FromUnitID, mult: cv.Multiplier, conv: cv, buy: cv.PurchasePrice}, cv.SellingPrice, cv.MarkupPercent)
			byID[u.id], units = u, append(units, u)
		}
	}

	type row struct {
		u *importUnit
		l importLine
	}
	var rows []row
	seen := map[uuid.UUID]bool{}
	for i, l := range g.lines {
		at := func(s string, a ...interface{}) error {
			if len(g.lines) > 1 {
				return fmt.Errorf("baris %d: %s", l.n, fmt.Sprintf(s, a...))
			}
			return fmt.Errorf(s, a...)
		}
		id := p.BaseUnitID
		if t := l.text("unit"); t != "" {
			if id, err = r.ref("unit", t); err != nil {
				return nil, nil, at("%s", err)
			}
		} else if id == nil || isNew || i > 0 {
			return nil, nil, at("Satuan wajib diisi")
		}
		mult, hasMult := l.vals["isi"].(float64)
		u := byID[*id]
		if !hasMult {
			switch {
			case u != nil:
				mult = u.mult
			case i == 0 && base == nil:
				mult = 1
			case kind == "SATU_HARGA":
				return nil, nil, at("satuan terkecil item ini %s, tidak bisa diganti lewat impor", base.name)
			default:
				return nil, nil, at("Isi wajib diisi untuk satuan %s", unitName(*id))
			}
		}
		if seen[*id] {
			return nil, nil, at("satuan %s ditulis dua kali", unitName(*id))
		}
		seen[*id] = true
		switch {
		case u != nil && u.mult != mult:
			return nil, nil, at("isi %s di sistem %s, di file %s. Isi satuan yang sudah ada tidak diubah lewat impor", u.name, importNum(u.mult), importNum(mult))
		case u == nil && mult == 1 && base != nil:
			return nil, nil, at("satuan terkecil item ini %s; hanya satu satuan yang boleh berisi 1", base.name)
		case u == nil && mult < 1:
			return nil, nil, at("Isi %s harus 1 atau lebih", unitName(*id))
		}
		if u == nil {
			u = &importUnit{id: *id, name: unitName(*id), mult: mult, isNew: true, dirty: true, tiers: map[int]importTier{}}
			byID[u.id] = u
			if mult == 1 {
				base = u
				units = append([]*importUnit{u}, units...)
			} else {
				u.conv = &models.UnitConversion{}
				units = append(units, u)
			}
			if !isNew {
				changes = append(changes, fmt.Sprintf("Satuan %s isi %s ditambahkan", u.name, importNum(mult)))
			}
		}
		rows = append(rows, row{u, l})
	}
	if base == nil {
		return nil, nil, errors.New("satuan terkecil belum ada; salah satu baris item ini harus berisi Isi = 1")
	}
	if !isNew && was != kind {
		changes = append(changes, importChange("Jenis harga", was, kind))
	}

	for pass := 0; pass < 2; pass++ { // satuan terkecil dulu: harga belinya menjadi dasar satuan lain
		for _, x := range rows {
			u := x.u
			if (u == base) != (pass == 0) {
				continue
			}
			u.barcode = x.l.text("barcode")
			oldBuy, oldTiers := u.buy, map[int]importTier{}
			for k, t := range u.tiers {
				oldTiers[k] = t
			}
			if v, ok := x.l.vals["buy"].(float64); ok {
				u.buy = v
			} else if u.isNew && u != base {
				u.buy = round2(base.buy * u.mult)
			}
			if u.buy > importMoneyMax {
				return nil, nil, fmt.Errorf("harga beli %s terlalu besar", u.name)
			}
			for i := 1; i <= 6; i++ {
				price, hasP := x.l.vals[fmt.Sprintf("price%d", i)].(float64)
				qty, hasQ := x.l.vals[fmt.Sprintf("qty%d", i)].(float64)
				if !hasP && !hasQ {
					continue
				}
				t, had := u.tiers[i]
				if hasP {
					t.price = price
				}
				if hasQ {
					t.qty = qty
				} else if !had {
					t.qty = 1
				}
				if kind == "JUMLAH" && i > 1 && !had && (!hasP || !hasQ) {
					return nil, nil, fmt.Errorf("baris %d: Jumlah %d dan Harga %d harus diisi berpasangan", x.l.n, i, i)
				}
				u.tiers[i] = t
			}
			if kind == "JUMLAH" {
				last := 0.0
				for i := 1; i <= 4; i++ {
					t, ok := u.tiers[i]
					if !ok {
						continue
					}
					if t.qty <= last {
						return nil, nil, fmt.Errorf("baris %d: Jumlah %d (%s) harus lebih besar dari jumlah sebelumnya", x.l.n, i, importNum(t.qty))
					}
					last = t.qty
				}
			}
			if u.buy != oldBuy {
				u.dirty = true
				if !u.isNew {
					changes = append(changes, importChange("Harga beli "+u.name, importNum(oldBuy), importNum(u.buy)))
				}
			}
			for i := 1; i <= 6; i++ {
				t, ok := u.tiers[i]
				if !ok {
					continue
				}
				o := oldTiers[i]
				if t.price == o.price && t.qty == o.qty && u.buy == oldBuy {
					continue
				}
				u.dirty = true
				t.markup = importMarkup(u.buy, t.price)
				u.tiers[i] = t
				label := "Harga jual "
				if kind == "LEVEL" || kind == "JUMLAH" {
					label = fmt.Sprintf("Harga %d ", i)
				}
				if !u.isNew && t.price != o.price {
					changes = append(changes, importChange(label+u.name, importNum(o.price), importNum(t.price)))
				}
				if !u.isNew && t.qty != o.qty && kind == "JUMLAH" {
					changes = append(changes, importChange(fmt.Sprintf("Jumlah %d %s", i, u.name), importNum(o.qty), importNum(t.qty)))
				}
			}
		}
	}
	return units, changes, nil
}

func (r *importRun) saveImportItem(p *models.Product, units []*importUnit, fields []string, isNew bool) error {
	base := units[0]
	p.BaseUnitID, p.PricingType = &base.id, r.kind.pricing
	p.PurchasePrice, p.SellingPrice, p.MarkupPercent, p.Barcode = base.buy, base.tiers[1].price, base.tiers[1].markup, base.barcode
	sold := p.IsSoldInPharmacy
	p.Conversions, p.Prices = nil, nil
	if isNew {
		if err := r.tx.Omit(clause.Associations).Create(p).Error; err != nil {
			return err
		}
		if !sold { // nilai bawaan kolom = true sehingga false diabaikan saat dibuat
			if err := r.tx.Model(p).UpdateColumn("is_sold_in_pharmacy", false).Error; err != nil {
				return err
			}
		}
	} else {
		fields = append(fields, "BaseUnitID", "PricingType", "PurchasePrice", "SellingPrice", "MarkupPercent", "Barcode")
		if err := r.tx.Model(p).Select(fields).Updates(p).Error; err != nil {
			return err
		}
		if contains(fields, "Weight") {
			if err := models.FillMissingWeights(r.tx, p.ID); err != nil {
				return err
			}
		}
	}
	for _, u := range units {
		if u.conv != nil && (u.dirty || u.isNew || u.barcode != u.conv.Barcode) {
			cv := u.conv
			cv.Barcode, cv.PurchasePrice, cv.SellingPrice, cv.MarkupPercent = u.barcode, u.buy, u.tiers[1].price, u.tiers[1].markup
			if u.isNew {
				cv.ProductID, cv.FromUnitID, cv.ToUnitID, cv.Multiplier = p.ID, u.id, base.id, u.mult
				if err := r.tx.Omit(clause.Associations).Create(cv).Error; err != nil {
					return err
				}
			} else if err := r.tx.Model(cv).Select("Barcode", "PurchasePrice", "SellingPrice", "MarkupPercent").Updates(cv).Error; err != nil {
				return err
			}
		}
		if !u.dirty {
			continue
		}
		// Daftar harga satuan ini ditulis ulang (harga khusus grup pelanggan tidak disentuh)
		if err := r.tx.Unscoped().Where("product_id = ? AND unit_id = ? AND customer_group_id IS NULL", p.ID, u.id).Delete(&models.ProductPrice{}).Error; err != nil {
			return err
		}
		for i := 1; i <= 6; i++ {
			t, ok := u.tiers[i]
			if !ok || t.price <= 0 {
				continue
			}
			if err := r.tx.Create(&models.ProductPrice{ProductID: p.ID, UnitID: u.id, PriceType: r.kind.pricing, TierIndex: i, MinQty: t.qty, MarkupPercent: t.markup, Price: t.price}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
