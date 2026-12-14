package wallet

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/oosleepy/blackledger/internal/wallet/walletdb"
)

// confusion = posting vs entry
//            posting is what is asked to record
//            entry is what gets recorded and saved

// Posting is one line of a transaction: ie money in or out of an account
type Posting struct {
	AccountID uuid.UUID
	Direction Direction
	Amount    int64
	Currency  string
}

// NewTransaction is the new tranaction we want to record
type NewTransaction struct {
	Description string
	Postings    []Posting
}

// Transaction is posted journal entry together with its entries
type Transaction struct {
	walletdb.Transaction
	Entires []Entry `json:"entries"`
}

// inTx runs fn inside db transactions, handling it queries bound to that
// transaction. It commits when fn returns nil, or rolls back otherwise
func (s *Store) inTx(ctx context.Context, fn func(q *walletdb.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}

	// Rollback is a no-op once the transaction has committed so deferring it
	// covers every early return and even a panic in one line
	// basically after commite it can rollback so we just put a defer that makes sure everythign runs
	// before reaching the rollback
	defer tx.Rollback(ctx)

	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}

	// Defferred constratins liek out balance check , at commit
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

// PostTransaction records a transaction and all of its entries atomically:
// either every entry is stored, or none are. Postgres rejects the whole thing
// at commit if its debits and credits don't balance.
func (s *Store) PostTransaction(ctx context.Context, nt NewTransaction) (Transaction, error) {
	// create the transaction we are creating in a variable
	// we will be adding the stuff to this
	var posted Transaction

	err := s.inTx(ctx, func(q *walletdb.Queries) error {
		// create transction with the desctiption
		journal, err := q.CreateTransactions(ctx, nt.Description)
		if err != nil {
			return fmt.Errorf("create transaction: %w", err)
		}
		posted.Transaction = journal

		// for each new posting in the nt
		// copy it over and put the transaction id as the current transactions id
		for _, p := range nt.Postings {
			entry, err := q.CreateEntry(ctx, walletdb.CreateEntryParams{
				TransactionID: journal.ID,
				AccountID:     p.AccountID,
				Direction:     p.Direction,
				Amount:        p.Amount,
				Currency:      p.Currency,
			})
			if err != nil {
				return fmt.Errorf("insert entry: %w", err)
			}
			posted.Entires = append(posted.Entires, entry)
		}
		return nil
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("post transaction: %w", err)
	}
	return posted, nil
}
