package api

import (
	httpaccountshandler "coderchirag/folio-tracker/lib/api/http/handlers/accounts"
	httpuploadshandler "coderchirag/folio-tracker/lib/api/http/handlers/uploads"
	"coderchirag/folio-tracker/lib/db"
	"coderchirag/folio-tracker/lib/db/repository"
	assettypesrepo "coderchirag/folio-tracker/lib/db/repository/asset_types"
	datasourcesrepo "coderchirag/folio-tracker/lib/db/repository/data_sources"
	importsrepo "coderchirag/folio-tracker/lib/db/repository/imports"
	instrumentsrepo "coderchirag/folio-tracker/lib/db/repository/instruments"
	jobsrepo "coderchirag/folio-tracker/lib/db/repository/jobs"
	transactiontypesrepo "coderchirag/folio-tracker/lib/db/repository/transaction_types"
	transactionsrepo "coderchirag/folio-tracker/lib/db/repository/transactions"
	usersrepo "coderchirag/folio-tracker/lib/db/repository/users"
	"coderchirag/folio-tracker/lib/registry"
	"coderchirag/folio-tracker/lib/service/accounts"
	"coderchirag/folio-tracker/lib/service/assetshandler"
	"coderchirag/folio-tracker/lib/service/instruments/stocks"
	stocksgroww "coderchirag/folio-tracker/lib/service/instruments/stocks/providers/groww"
	"coderchirag/folio-tracker/lib/service/tabular"
	"context"

	"github.com/jmoiron/sqlx"
)

type repoStore struct {
	DataSource      *datasourcesrepo.DataSource
	AssetType       *assettypesrepo.AssetType
	TransactionType *transactiontypesrepo.TransactionType

	User        *usersrepo.User
	Import      *importsrepo.Import
	Job         *jobsrepo.Job
	Instrument  *instrumentsrepo.Instrument
	Transaction *transactionsrepo.Transaction
}

type svcStore struct {
	Accounts      *accounts.Accounts
	AssetsHandler *assetshandler.AssetsHandler

	Stocks      *stocks.Stocks
	StocksGroww *stocksgroww.Groww

	Parser *tabular.Tabular
}

type handlerStore struct {
	Accounts *httpaccountshandler.HTTPHandler
	Uploads  *httpuploadshandler.HTTPHandler
}

func getRepos(db db.DBTX) *repoStore {
	return &repoStore{
		DataSource:      datasourcesrepo.New(db),
		AssetType:       assettypesrepo.New(db),
		TransactionType: transactiontypesrepo.New(db),

		User:        usersrepo.New(db),
		Import:      importsrepo.New(db),
		Job:         jobsrepo.New(db),
		Instrument:  instrumentsrepo.New(db),
		Transaction: transactionsrepo.New(db),
	}
}

func getRegistries(ctx context.Context, repos *repoStore) *registry.Registry {
	p := &registry.RegistryLoadParams{
		DataSourceStore:      repos.DataSource,
		AssetTypeStore:       repos.AssetType,
		TransactionTypeStore: repos.TransactionType,
	}
	reg, err := registry.Load(ctx, p) // To be used later when Handler is implemented
	if err != nil {
		fatal("registry load", err)
	}
	return reg
}

func getServices(sqlDB *sqlx.DB, reg *registry.Registry, repos *repoStore) *svcStore {
	tabular := tabular.New()

	stocksGroww := stocksgroww.New(tabular, &stocksgroww.Registry{
		AssetType:       reg.AssetType(),
		TransactionType: reg.TransactionType(),
		DataSource:      reg.DataSource(),
	})

	stocks := stocks.New(&stocks.StocksParams{
		Providers: []stocks.Provider{stocksGroww},
		Repos: &stocks.TxRepos{
			Instruments: repos.Instrument,
		},
		Reg: &stocks.Registry{
			AssetType: reg.AssetType(),
		},
		Tx: repository.NewTransactor(
			sqlDB,
			func(tx db.DBTX) *stocks.TxRepos {
				return &stocks.TxRepos{
					Instruments: repos.Instrument.WithTx(tx),
				}
			},
			2, // maxRetries
		),
		BatchSize: &stocks.BatchSize{
			MaxImportTxnBatchSize: 500,
		},
	})

	assetsHandler := assetshandler.New(
		[]assetshandler.Instrument{stocks},
		&assetshandler.TxRepos{
			Imports:      repos.Import,
			Transactions: repos.Transaction,
			Jobs:         repos.Job,
			Users:        repos.User,
		},
		repository.NewTransactor(
			sqlDB,
			func(tx db.DBTX) *assetshandler.TxRepos {
				return &assetshandler.TxRepos{
					Imports:      repos.Import.WithTx(tx),
					Transactions: repos.Transaction.WithTx(tx),
					Jobs:         repos.Job.WithTx(tx),
					Users:        repos.User.WithTx(tx),
				}
			},
			2, // maxRetries
		),
	)

	return &svcStore{
		Accounts: accounts.New(
			&accounts.Repos{
				Users: repos.User,
			},
			repository.NewTransactor(
				sqlDB,
				func(tx db.DBTX) *accounts.Repos {
					return &accounts.Repos{
						Users: repos.User.WithTx(tx),
					}
				},
				2, // maxRetries
			),
		),
		AssetsHandler: assetsHandler,

		Stocks:      stocks,
		StocksGroww: stocksGroww,

		Parser: tabular,
	}
}

func getHandlers(reg *registry.Registry, services *svcStore) *handlerStore {
	return &handlerStore{
		Accounts: httpaccountshandler.New(services.Accounts),
		Uploads:  httpuploadshandler.New(services.AssetsHandler, reg.DataSource()),
	}
}
