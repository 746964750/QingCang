package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// Account is a brokerage or fund platform account.
type Account struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Channel string `json:"channel"`
}

// Position is the current snapshot of one fund holding.
type Position struct {
	ID           int64   `json:"id"`
	AccountID    int64   `json:"accountId"`
	FundCode     string  `json:"fundCode"`
	FundName     string  `json:"fundName"`
	Shares       float64 `json:"shares"`
	CostAmount   float64 `json:"costAmount"`
	AvgCost      float64 `json:"avgCost"`
	FirstBuyDate string  `json:"firstBuyDate"`
	DividendMode string  `json:"dividendMode"`
	Note         string  `json:"note"`
}

// Txn is one ledger entry. Type is buy/sell/dividend/bonus.
type Txn struct {
	ID         int64   `json:"id"`
	PositionID int64   `json:"positionId"`
	Type       string  `json:"type"`
	Date       string  `json:"date"`
	Shares     float64 `json:"shares"`
	Price      float64 `json:"price"`
	Amount     float64 `json:"amount"`
	Fee        float64 `json:"fee"`
	Note       string  `json:"note"`
}

// EnsureDefaultAccount creates a default account on first run.
func (s *Store) EnsureDefaultAccount(ctx context.Context) (Account, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,name,channel FROM account ORDER BY id LIMIT 1`)
	if err != nil {
		return Account{}, err
	}
	if len(rows.Values) > 0 {
		r := rows.Values[0]
		return Account{ID: int64(f64(r, 0)), Name: str(r, 1), Channel: str(r, 2)}, nil
	}
	res, err := s.DB.Execute(ctx, `INSERT INTO account(name,channel) VALUES(?,?)`, "默认账户", "手动录入")
	if err != nil {
		return Account{}, err
	}
	return Account{ID: res.LastInsertID, Name: "默认账户", Channel: "手动录入"}, nil
}

// AddAccount inserts an account.
func (s *Store) AddAccount(ctx context.Context, name, channel string) (Account, error) {
	if name == "" {
		name = "账户"
	}
	res, err := s.DB.Execute(ctx, `INSERT INTO account(name,channel) VALUES(?,?)`, name, channel)
	if err != nil {
		return Account{}, err
	}
	return Account{ID: res.LastInsertID, Name: name, Channel: channel}, nil
}

// ListAccounts returns all accounts.
func (s *Store) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,name,channel FROM account ORDER BY id`)
	if err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, Account{ID: int64(f64(r, 0)), Name: str(r, 1), Channel: str(r, 2)})
	}
	return out, nil
}

// EnsurePosition creates an empty position for account+fund when missing.
func (s *Store) EnsurePosition(ctx context.Context, accountID int64, fundCode, note string) (int64, error) {
	rows, err := s.DB.Query(ctx, `SELECT id FROM position WHERE account_id=? AND fund_code=?`, accountID, fundCode)
	if err != nil {
		return 0, err
	}
	if len(rows.Values) > 0 {
		return int64(f64(rows.Values[0], 0)), nil
	}
	res, err := s.DB.Execute(ctx, `INSERT INTO position(account_id,fund_code,shares,cost_amount,dividend_mode,note) VALUES(?,?,0,0,'cash',?)`, accountID, fundCode, note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertID, nil
}

// ListPositions returns all positions joined with fund names and latest NAV.
func (s *Store) ListPositions(ctx context.Context) ([]Position, error) {
	rows, err := s.DB.Query(ctx, `SELECT p.id,p.account_id,p.fund_code,COALESCE(f.name,''),p.shares,p.cost_amount,
		p.first_buy_date,COALESCE(p.dividend_mode,'cash'),COALESCE(p.note,'')
		FROM position p LEFT JOIN fund f ON f.code=p.fund_code ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	out := make([]Position, 0, len(rows.Values))
	for _, r := range rows.Values {
		p := Position{
			ID: int64(f64(r, 0)), AccountID: int64(f64(r, 1)), FundCode: str(r, 2), FundName: str(r, 3),
			Shares: f64(r, 4), CostAmount: f64(r, 5), FirstBuyDate: str(r, 6), DividendMode: str(r, 7), Note: str(r, 8),
		}
		if p.Shares > 0 {
			p.AvgCost = p.CostAmount / p.Shares
		}
		out = append(out, p)
	}
	return out, nil
}

// GetPosition returns one position by id.
func (s *Store) GetPosition(ctx context.Context, id int64) (Position, bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT p.id,p.account_id,p.fund_code,COALESCE(f.name,''),p.shares,p.cost_amount,
		p.first_buy_date,COALESCE(p.dividend_mode,'cash'),COALESCE(p.note,'')
		FROM position p LEFT JOIN fund f ON f.code=p.fund_code WHERE p.id=?`, id)
	if err != nil {
		return Position{}, false, err
	}
	if len(rows.Values) == 0 {
		return Position{}, false, nil
	}
	r := rows.Values[0]
	p := Position{ID: int64(f64(r, 0)), AccountID: int64(f64(r, 1)), FundCode: str(r, 2), FundName: str(r, 3), Shares: f64(r, 4), CostAmount: f64(r, 5), FirstBuyDate: str(r, 6), DividendMode: str(r, 7), Note: str(r, 8)}
	if p.Shares > 0 {
		p.AvgCost = p.CostAmount / p.Shares
	}
	return p, true, nil
}

// AddTxn inserts a ledger entry and recomputes the position snapshot.
func (s *Store) AddTxn(ctx context.Context, t Txn) (Txn, error) {
	if t.Type == "" {
		t.Type = "buy"
	}
	if t.Date == "" {
		t.Date = time.Now().Format("2006-01-02")
	}
	if t.Amount == 0 {
		t.Amount = t.Shares * t.Price
	}
	res, err := s.DB.Execute(ctx, `INSERT INTO txn(position_id,type,date,shares,price,amount,fee,note) VALUES(?,?,?,?,?,?,?,?)`,
		t.PositionID, t.Type, t.Date, t.Shares, t.Price, t.Amount, t.Fee, t.Note)
	if err != nil {
		return Txn{}, err
	}
	t.ID = res.LastInsertID
	if err := s.RecomputePosition(ctx, t.PositionID); err != nil {
		return Txn{}, err
	}
	return t, nil
}

// DeleteTxn removes a ledger entry and recomputes the position.
func (s *Store) DeleteTxn(ctx context.Context, id int64) error {
	rows, err := s.DB.Query(ctx, `SELECT position_id FROM txn WHERE id=?`, id)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return nil
	}
	pid := int64(f64(rows.Values[0], 0))
	if _, err := s.DB.Execute(ctx, `DELETE FROM txn WHERE id=?`, id); err != nil {
		return err
	}
	return s.RecomputePosition(ctx, pid)
}

// ListTxns returns ledger entries for a position ordered by date.
func (s *Store) ListTxns(ctx context.Context, positionID int64) ([]Txn, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,position_id,type,date,shares,price,amount,fee,COALESCE(note,'') FROM txn WHERE position_id=? ORDER BY date,id`, positionID)
	if err != nil {
		return nil, err
	}
	out := make([]Txn, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, Txn{ID: int64(f64(r, 0)), PositionID: int64(f64(r, 1)), Type: str(r, 2), Date: str(r, 3), Shares: f64(r, 4), Price: f64(r, 5), Amount: f64(r, 6), Fee: f64(r, 7), Note: str(r, 8)})
	}
	return out, nil
}

// RecomputePosition rebuilds shares/cost from the transaction ledger.
// Buy: shares and cost increase. Sell: cost is reduced by average cost.
// Dividend: cash income, no share change. Bonus: shares increase, cost unchanged.
func (s *Store) RecomputePosition(ctx context.Context, positionID int64) error {
	rows, err := s.DB.Query(ctx, `SELECT id,type,date,shares,price,amount,fee FROM txn WHERE position_id=? ORDER BY date,id`, positionID)
	if err != nil {
		return err
	}
	type row struct {
		typ, date           string
		shares, amount, fee float64
	}
	list := make([]row, 0, len(rows.Values))
	for _, r := range rows.Values {
		list = append(list, row{typ: str(r, 1), date: str(r, 2), shares: f64(r, 3), amount: f64(r, 5), fee: f64(r, 6)})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].date < list[j].date })
	shares, cost := 0.0, 0.0
	first := ""
	for _, t := range list {
		switch t.typ {
		case "buy":
			shares += t.shares
			cost += t.amount + t.fee
			if first == "" || t.date < first {
				first = t.date
			}
		case "sell":
			if shares > 0 {
				avg := cost / shares
				sold := math.Min(t.shares, shares)
				cost -= avg * sold
				shares -= sold
			}
		case "bonus":
			shares += t.shares
		case "dividend":
			// Cash dividend reduces the holding cost in the user's mental model.
			cost -= t.amount
		}
	}
	if shares < 0.000001 {
		shares = 0
	}
	if math.Abs(cost) < 0.005 {
		cost = 0
	}
	_, err = s.DB.Execute(ctx, `UPDATE position SET shares=?,cost_amount=?,first_buy_date=? WHERE id=?`, shares, cost, first, positionID)
	if err != nil {
		return fmt.Errorf("store: recompute position %d: %w", positionID, err)
	}
	return nil
}

// UpdatePositionMeta updates note/dividend mode.
func (s *Store) UpdatePositionMeta(ctx context.Context, id int64, dividendMode, note string) error {
	if dividendMode == "" {
		dividendMode = "cash"
	}
	_, err := s.DB.Execute(ctx, `UPDATE position SET dividend_mode=?,note=? WHERE id=?`, dividendMode, note, id)
	return err
}

// DeletePosition removes a position and its ledger entries.
func (s *Store) DeletePosition(ctx context.Context, id int64) error {
	_, err := s.DB.Transaction(ctx, []sqlite.Statement{
		{SQL: `DELETE FROM txn WHERE position_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM position WHERE id=?`, Args: []any{id}},
	})
	return err
}
