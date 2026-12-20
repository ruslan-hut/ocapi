package entity

import (
	"net/http"
	"ocapi/internal/lib/validate"
)

// phoneKeyDigits is the number of trailing digits that identify a telephone:
// country and trunk prefixes (+380, 0) differ between accounts of one person.
const phoneKeyDigits = 9

// PhoneKey returns the last nine digits of a telephone, or "" when it has fewer digits.
func PhoneKey(telephone string) string {
	digits := make([]byte, 0, len(telephone))
	for i := 0; i < len(telephone); i++ {
		if c := telephone[i]; c >= '0' && c <= '9' {
			digits = append(digits, c)
		}
	}
	if len(digits) < phoneKeyDigits {
		return ""
	}
	return string(digits[len(digits)-phoneKeyDigits:])
}

// DuplicateAccount is one of several customer accounts sharing a telephone.
type DuplicateAccount struct {
	CustomerId      int64  `json:"customer_id"`
	CustomerGroupId int    `json:"customer_group_id"`
	Status          int    `json:"status"`
	Telephone       string `json:"telephone"`
	Email           string `json:"email"`
	FirstName       string `json:"firstname"`
	LastName        string `json:"lastname"`
	Orders          int    `json:"orders"`
	LastOrder       string `json:"last_order"`
}

// CustomerDuplicate lists the accounts sharing one telephone key.
type CustomerDuplicate struct {
	Telephone string              `json:"telephone"`
	Customers []*DuplicateAccount `json:"customers"`
}

// CustomerMerge asks to merge all accounts of a telephone into the main one.
type CustomerMerge struct {
	Telephone       string `json:"telephone" validate:"required"`
	CustomerId      int64  `json:"customer_id" validate:"min=0"`
	CustomerGroupId int    `json:"customer_group_id" validate:"required,min=1"`
}

// CustomerMergeRequest is a batch of merges; with DryRun nothing is written.
type CustomerMergeRequest struct {
	Data   []*CustomerMerge `json:"data" validate:"required,min=1,dive,required"`
	DryRun bool             `json:"dry_run"`
}

func (c *CustomerMergeRequest) Bind(_ *http.Request) error {
	return validate.Struct(c)
}

// CustomerMergeResult reports the merge of one telephone. Moved counts rows of the
// duplicates reassigned to the main account per table; Kept, filled on a dry run only,
// counts rows of the duplicates in other tables that the merge leaves in place.
type CustomerMergeResult struct {
	Telephone       string           `json:"telephone"`
	CustomerId      int64            `json:"customer_id,omitempty"`
	CustomerGroupId int              `json:"customer_group_id,omitempty"`
	Disabled        []int64          `json:"disabled"`
	Moved           map[string]int64 `json:"moved,omitempty"`
	Kept            map[string]int64 `json:"kept,omitempty"`
	Error           string           `json:"error,omitempty"`
}
