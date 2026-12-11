package worker

import (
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
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/registry"
	"coderchirag/folio-tracker/lib/service/assetshandler"
	"coderchirag/folio-tracker/lib/service/instruments/stocks"
	stocksgroww "coderchirag/folio-tracker/lib/service/instruments/stocks/providers/groww"
	"coderchirag/folio-tracker/lib/service/scheduler"
	"coderchirag/folio-tracker/lib/service/tabular"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jmoiron/sqlx"
)

type repoStore struct {
	DataSource      *datasourcesrepo.DataSource
	AssetType       *assettypesrepo.AssetType
	TransactionType *transactiontypesrepo.TransactionType

	User        *usersrepo.User
	Job         *jobsrepo.Job
	Import      *importsrepo.Import
	Instrument  *instrumentsrepo.Instrument
	Transaction *transactionsrepo.Transaction
}

type handlersStore struct {
	Imports *scheduler.Queue
}

func getRepos(db db.DBTX) *repoStore {
	return &repoStore{
		DataSource:      datasourcesrepo.New(db),
		AssetType:       assettypesrepo.New(db),
		TransactionType: transactiontypesrepo.New(db),

		User:        usersrepo.New(db),
		Job:         jobsrepo.New(db),
		Import:      importsrepo.New(db),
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

func getHandlers(sqlDB *sqlx.DB, reg *registry.Registry, repos *repoStore) *handlersStore {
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

	return &handlersStore{
		Imports: &scheduler.Queue{
			Name:          "Imports",
			Type:          domain.JobImportProcess,
			Handler:       assetsHandler,
			Concurrency:   5,
			Lease:         30 * time.Second,
			LeaseMargin:   10 * time.Second,
			MinRetry:      5 * time.Second,
			MaxRetry:      30 * time.Second,
			ShutdownGrace: 10 * time.Second,
		},
	}
}

func getScheduler(sqlDB *sqlx.DB, repos *repoStore, handlers *handlersStore) *scheduler.Scheduler {
	hostname, err := os.Hostname()
	if err != nil {
		fatal("hostname", err)
	}
	s, err := scheduler.New(
		&scheduler.SchedulerParams{
			Tx: repository.NewTransactor(
				sqlDB,
				func(tx db.DBTX) *scheduler.TxRepos {
					return &scheduler.TxRepos{
						Jobs: repos.Job.WithTx(tx),
					}
				},
				2, // maxRetries
			),
			Jobs: repos.Job,
			Queues: []*scheduler.Queue{
				handlers.Imports,
			},
			WorkerID:       fmt.Sprintf("%s:%d", hostname, os.Getpid()),
			MinPoll:        10 * time.Second,
			MaxPoll:        2 * time.Minute,
			ReleaseTimeout: 10 * time.Second,
			ReapInterval:   30 * time.Second,
			ReapLimit:      500,
		},
	)
	if err != nil {
		fatal("new scheduler", err)
	}
	return s
}
