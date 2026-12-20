package database

import (
	"database/sql"
	"errors"
	"fmt"
	"ocapi/entity"
	"slices"
	"sort"
	"strings"
	"time"
)

// mergeTables hold the history of a customer account; rows of duplicate accounts move to
// the main one. Tables missing in the shop's schema are skipped.
var mergeTables = []string{
	"order",
	"address",
	"customer_reward",
	"customer_transaction",
	"customer_wishlist",
	"customer_history",
	"return",
	"coupon_history",
	"review",
	"customer_product_special",
}

// mergeAccount is a customer account sharing a telephone, with the data that ranks it.
type mergeAccount struct {
	id        int64
	group     int
	status    int
	addressId int64
	lastOrder time.Time
	lastLogin time.Time
}

// preferred reports whether a ranks above b as the main account: the latest order,
// then an active account, then the latest login, then the newest account.
func (a *mergeAccount) preferred(b *mergeAccount) bool {
	if !a.lastOrder.Equal(b.lastOrder) {
		return a.lastOrder.After(b.lastOrder)
	}
	if a.status != b.status {
		return a.status > b.status
	}
	if !a.lastLogin.Equal(b.lastLogin) {
		return a.lastLogin.After(b.lastLogin)
	}
	return a.id > b.id
}

type orderStat struct {
	count int
	last  time.Time
}

// CustomerDuplicates returns the telephones shared by more than one customer account,
// compared by the last nine digits.
func (s *MySql) CustomerDuplicates() ([]*entity.CustomerDuplicate, error) {
	query := fmt.Sprintf("SELECT customer_id, customer_group_id, status, telephone, email, firstname, lastname "+
		"FROM `%scustomer` WHERE telephone <> '' ORDER BY customer_id", s.prefix)
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)

	byPhone := make(map[string][]*entity.DuplicateAccount)
	for rows.Next() {
		a := &entity.DuplicateAccount{}
		if err = rows.Scan(&a.CustomerId, &a.CustomerGroupId, &a.Status, &a.Telephone, &a.Email, &a.FirstName, &a.LastName); err != nil {
			return nil, err
		}
		if key := entity.PhoneKey(a.Telephone); key != "" {
			byPhone[key] = append(byPhone[key], a)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	var phones []string
	var ids []interface{}
	for phone, accounts := range byPhone {
		if len(accounts) < 2 {
			continue
		}
		phones = append(phones, phone)
		for _, a := range accounts {
			ids = append(ids, a.CustomerId)
		}
	}
	sort.Strings(phones)

	orders, err := s.customerOrderStats(ids)
	if err != nil {
		return nil, fmt.Errorf("order stats: %w", err)
	}

	result := make([]*entity.CustomerDuplicate, 0, len(phones))
	for _, phone := range phones {
		accounts := byPhone[phone]
		for _, a := range accounts {
			if stat, ok := orders[a.CustomerId]; ok {
				a.Orders = stat.count
				if !stat.last.IsZero() {
					a.LastOrder = stat.last.Format(entity.SqlDateTimeLayout)
				}
			}
		}
		result = append(result, &entity.CustomerDuplicate{Telephone: phone, Customers: accounts})
	}
	return result, nil
}

// MergeCustomers merges, for every telephone in the batch, all accounts sharing it into
// the main account: history rows move to the main account, it gets the requested group
// and status 1, the other accounts get status 0. Each telephone is merged in its own
// transaction; a failed telephone is reported in its result and the batch goes on.
// With dryRun nothing is written and the result tells what a merge would do.
func (s *MySql) MergeCustomers(items []*entity.CustomerMerge, dryRun bool) ([]*entity.CustomerMergeResult, error) {
	tables, err := s.customerIdTables()
	if err != nil {
		return nil, fmt.Errorf("customer tables: %w", err)
	}
	groups, err := s.customerGroups()
	if err != nil {
		return nil, fmt.Errorf("customer groups: %w", err)
	}
	results := make([]*entity.CustomerMergeResult, 0, len(items))
	for _, item := range items {
		res := &entity.CustomerMergeResult{Telephone: item.Telephone, Disabled: make([]int64, 0)}
		if !groups[item.CustomerGroupId] {
			res.Error = fmt.Sprintf("customer group %d not found", item.CustomerGroupId)
		} else if err = s.mergePhone(tables, item, dryRun, res); err != nil {
			res.Error = err.Error()
		}
		results = append(results, res)
	}
	return results, nil
}

func (s *MySql) mergePhone(tables map[string]bool, item *entity.CustomerMerge, dryRun bool, res *entity.CustomerMergeResult) error {
	key := entity.PhoneKey(item.Telephone)
	if key == "" {
		return errors.New("telephone has fewer than 9 digits")
	}
	res.Telephone = key

	accounts, err := s.phoneAccounts(key, tables["customer_ip"])
	if err != nil {
		return fmt.Errorf("read accounts: %w", err)
	}
	if len(accounts) == 0 {
		return errors.New("no customer with this telephone")
	}

	main := accounts[0]
	for _, a := range accounts {
		if a.id == item.CustomerId {
			main = a
			break
		}
	}
	var dups []interface{}
	for _, a := range accounts {
		if a != main {
			dups = append(dups, a.id)
			res.Disabled = append(res.Disabled, a.id)
		}
	}
	res.CustomerId = main.id
	res.CustomerGroupId = item.CustomerGroupId
	res.Moved = make(map[string]int64)

	if dryRun {
		if len(dups) == 0 {
			return nil
		}
		for table := range tables {
			if table == "customer" {
				continue
			}
			n, err := s.countCustomerRows(table, dups)
			if err != nil {
				return fmt.Errorf("count %s: %w", table, err)
			}
			if n == 0 {
				continue
			}
			if slices.Contains(mergeTables, table) {
				res.Moved[table] = n
			} else {
				if res.Kept == nil {
					res.Kept = make(map[string]int64)
				}
				res.Kept[table] = n
			}
		}
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if len(dups) > 0 {
		for _, table := range mergeTables {
			if !tables[table] {
				continue
			}
			n, err := s.moveCustomerRows(tx, table, main.id, dups)
			if err != nil {
				return fmt.Errorf("move %s: %w", table, err)
			}
			if n > 0 {
				res.Moved[table] = n
			}
		}
	}
	if tables["address"] {
		if err = s.fixMainAddress(tx, main, accounts); err != nil {
			return fmt.Errorf("main address: %w", err)
		}
	}
	if _, err = tx.Exec(fmt.Sprintf("UPDATE `%scustomer` SET customer_group_id = ?, status = 1 WHERE customer_id = ?", s.prefix),
		item.CustomerGroupId, main.id); err != nil {
		return fmt.Errorf("update main account: %w", err)
	}
	if len(dups) > 0 {
		if _, err = tx.Exec(fmt.Sprintf("UPDATE `%scustomer` SET status = 0 WHERE customer_id IN (%s)", s.prefix, placeholders(len(dups))),
			dups...); err != nil {
			return fmt.Errorf("disable duplicates: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// phoneAccounts returns the accounts whose telephone has the given key, the preferred
// main account first.
func (s *MySql) phoneAccounts(key string, withLogins bool) ([]*mergeAccount, error) {
	pattern := "%" + strings.Join(strings.Split(key, ""), "%") + "%"
	rows, err := s.db.Query(fmt.Sprintf("SELECT customer_id, customer_group_id, status, address_id, telephone "+
		"FROM `%scustomer` WHERE telephone LIKE ?", s.prefix), pattern)
	if err != nil {
		return nil, err
	}
	var accounts []*mergeAccount
	var ids []interface{}
	for rows.Next() {
		a := &mergeAccount{}
		var telephone string
		if err = rows.Scan(&a.id, &a.group, &a.status, &a.addressId, &telephone); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if entity.PhoneKey(telephone) == key {
			accounts = append(accounts, a)
			ids = append(ids, a.id)
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil || len(accounts) < 2 {
		return accounts, err
	}

	orders, err := s.customerOrderStats(ids)
	if err != nil {
		return nil, err
	}
	var logins map[int64]time.Time
	if withLogins {
		if logins, err = s.lastDates("customer_ip", ids); err != nil {
			return nil, err
		}
	}
	for _, a := range accounts {
		a.lastOrder = orders[a.id].last
		a.lastLogin = logins[a.id]
	}
	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].preferred(accounts[j])
	})
	return accounts, nil
}

// customerOrderStats returns the number and the latest date of placed orders
// (order_status_id > 0) per customer; customers without orders are absent.
func (s *MySql) customerOrderStats(ids []interface{}) (map[int64]orderStat, error) {
	stats := make(map[int64]orderStat)
	for _, chunk := range chunks(ids) {
		query := fmt.Sprintf("SELECT customer_id, COUNT(*), MAX(date_added) FROM `%sorder` "+
			"WHERE order_status_id > 0 AND customer_id IN (%s) GROUP BY customer_id", s.prefix, placeholders(len(chunk)))
		rows, err := s.db.Query(query, chunk...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var stat orderStat
			var last sql.NullTime
			if err = rows.Scan(&id, &stat.count, &last); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if last.Valid {
				stat.last = last.Time
			}
			stats[id] = stat
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return stats, nil
}

// lastDates returns MAX(date_added) of the table per customer.
func (s *MySql) lastDates(table string, ids []interface{}) (map[int64]time.Time, error) {
	dates := make(map[int64]time.Time)
	query := fmt.Sprintf("SELECT customer_id, MAX(date_added) FROM `%s%s` WHERE customer_id IN (%s) GROUP BY customer_id",
		s.prefix, table, placeholders(len(ids)))
	rows, err := s.db.Query(query, ids...)
	if err != nil {
		return nil, err
	}
	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)
	for rows.Next() {
		var id int64
		var last sql.NullTime
		if err = rows.Scan(&id, &last); err != nil {
			return nil, err
		}
		if last.Valid {
			dates[id] = last.Time
		}
	}
	return dates, rows.Err()
}

// customerIdTables returns the unprefixed names of the shop's tables that have
// a customer_id column.
func (s *MySql) customerIdTables() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT c.TABLE_NAME FROM information_schema.columns c
		JOIN information_schema.tables t ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
		WHERE c.TABLE_SCHEMA = DATABASE() AND c.COLUMN_NAME = 'customer_id' AND t.TABLE_TYPE = 'BASE TABLE'`)
	if err != nil {
		return nil, err
	}
	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)
	tables := make(map[string]bool)
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		if table, ok := strings.CutPrefix(name, s.prefix); ok {
			tables[table] = true
		}
	}
	return tables, rows.Err()
}

// moveCustomerSpecials moves personal prices of the duplicates, best ranked first, to the
// main account, dropping prices of products the main account already has: one customer
// may have several dated rows per product, so rows of two accounts are not combined.
func (s *MySql) moveCustomerSpecials(tx *sql.Tx, mainId int64, dups []interface{}) (int64, error) {
	var moved int64
	for _, dup := range dups {
		if _, err := tx.Exec(fmt.Sprintf("DELETE d FROM `%[1]scustomer_product_special` d "+
			"JOIN `%[1]scustomer_product_special` m ON m.product_id = d.product_id AND m.customer_id = ? "+
			"WHERE d.customer_id = ?", s.prefix), mainId, dup); err != nil {
			return 0, err
		}
		res, err := tx.Exec(fmt.Sprintf("UPDATE `%scustomer_product_special` SET customer_id = ? WHERE customer_id = ?", s.prefix),
			mainId, dup)
		if err != nil {
			return 0, err
		}
		moved += rowsAffected(res)
	}
	return moved, nil
}

// customerGroups returns the IDs of the shop's customer groups.
func (s *MySql) customerGroups() (map[int]bool, error) {
	rows, err := s.db.Query(fmt.Sprintf("SELECT customer_group_id FROM `%scustomer_group`", s.prefix))
	if err != nil {
		return nil, err
	}
	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)
	groups := make(map[int]bool)
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		groups[id] = true
	}
	return groups, rows.Err()
}

func (s *MySql) countCustomerRows(table string, customers []interface{}) (int64, error) {
	var n int64
	err := s.db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM `%s%s` WHERE customer_id IN (%s)",
		s.prefix, table, placeholders(len(customers))), customers...).Scan(&n)
	return n, err
}

// moveCustomerRows reassigns rows of the duplicates to the main account. Wishlist items
// and personal prices of products the main account already has are dropped instead.
func (s *MySql) moveCustomerRows(tx *sql.Tx, table string, mainId int64, dups []interface{}) (int64, error) {
	ignore := ""
	if table == "customer_wishlist" {
		ignore = "IGNORE "
	}
	if table == "customer_product_special" {
		return s.moveCustomerSpecials(tx, mainId, dups)
	}
	args := append([]interface{}{mainId}, dups...)
	res, err := tx.Exec(fmt.Sprintf("UPDATE %s`%s%s` SET customer_id = ? WHERE customer_id IN (%s)",
		ignore, s.prefix, table, placeholders(len(dups))), args...)
	if err != nil {
		return 0, err
	}
	moved := rowsAffected(res)
	if ignore != "" {
		if _, err = tx.Exec(fmt.Sprintf("DELETE FROM `%s%s` WHERE customer_id IN (%s)",
			s.prefix, table, placeholders(len(dups))), dups...); err != nil {
			return 0, err
		}
	}
	return moved, nil
}

// fixMainAddress points address_id of the main account to one of its addresses when it
// has none: the default address of the best ranked duplicate, else its newest address.
func (s *MySql) fixMainAddress(tx *sql.Tx, main *mergeAccount, accounts []*mergeAccount) error {
	owned := func(addressId int64) (bool, error) {
		var n int
		err := tx.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM `%saddress` WHERE address_id = ? AND customer_id = ?", s.prefix),
			addressId, main.id).Scan(&n)
		return n > 0, err
	}
	if main.addressId > 0 {
		ok, err := owned(main.addressId)
		if err != nil || ok {
			return err
		}
	}
	var addressId int64
	for _, a := range accounts {
		if a == main || a.addressId == 0 {
			continue
		}
		ok, err := owned(a.addressId)
		if err != nil {
			return err
		}
		if ok {
			addressId = a.addressId
			break
		}
	}
	if addressId == 0 {
		var last sql.NullInt64
		if err := tx.QueryRow(fmt.Sprintf("SELECT MAX(address_id) FROM `%saddress` WHERE customer_id = ?", s.prefix),
			main.id).Scan(&last); err != nil {
			return err
		}
		addressId = last.Int64
	}
	if addressId == main.addressId {
		return nil
	}
	_, err := tx.Exec(fmt.Sprintf("UPDATE `%scustomer` SET address_id = ? WHERE customer_id = ?", s.prefix), addressId, main.id)
	return err
}
