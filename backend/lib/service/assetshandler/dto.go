package assetshandler

type TxRepos struct {
	Imports      ImportRepo
	Transactions TransactionRepo
	Jobs         JobRepo
	Users        UserRepo
}
