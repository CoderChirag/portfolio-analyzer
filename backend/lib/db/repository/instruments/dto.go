package instrumentsrepo

import (
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/domain"
)

func toInstrumentModel(d *domain.Instrument) *model.Instruments {
	if d == nil {
		return nil
	}

	m := &model.Instruments{
		ID:          d.ID,
		AssetTypeID: d.AssetTypeID,
		Name:        d.Name,

		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}

	if d.ISIN != "" {
		m.Isin = &d.ISIN
	}

	return m
}

func toInstrumentDomain(m *model.Instruments) *domain.Instrument {
	if m == nil {
		return nil
	}

	d := &domain.Instrument{
		ID:          m.ID,
		AssetTypeID: m.AssetTypeID,
		Name:        m.Name,

		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}

	if m.Isin != nil {
		d.ISIN = *m.Isin
	}

	return d
}

func toInstrumentListingModel(d *domain.InstrumentListing) *model.InstrumentListings {
	if d == nil {
		return nil
	}

	return &model.InstrumentListings{
		ID:            d.ID,
		InstrumentID:  d.InstrumentID,
		Exchange:      d.Exchange,
		Symbol:        d.Symbol,
		SymbolRecency: d.SymbolRecency,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

func toInstrumentListingDomain(m *model.InstrumentListings) *domain.InstrumentListing {
	if m == nil {
		return nil
	}

	return &domain.InstrumentListing{
		ID:            m.ID,
		InstrumentID:  m.InstrumentID,
		Exchange:      m.Exchange,
		Symbol:        m.Symbol,
		SymbolRecency: m.SymbolRecency,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}
