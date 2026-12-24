package access

type UserRepository interface {
	List() ([]*User, error)
	Update(id string, change func(*User) error) (*User, error)
	FindByEmail(email string) (*User, error)
	FindByID(id string) (*User, error)
	Save(user *User) error
	NextID() string
}
