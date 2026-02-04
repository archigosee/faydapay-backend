package domain

import "time"

// User represents a verified person in the FaydaPay ecosystem
type User struct {
    ID        string    `json:"id"`         // Internal Unique ID
    FaydaID   string    `json:"fayda_id"`   // The 12-digit FIN
    FullName  string    `json:"full_name"`
    Verified  bool      `json:"is_verified"`
    CreatedAt time.Time `json:"created_at"`
}

// UserRepo defines how we talk to the database (without choosing the DB yet!)
type UserRepo interface {
    Create(user *User) error
    GetByFaydaID(id string) (*User, error)
}