package model

// OptimisticLockModel is a base model with optimistic locking support
// Use this model for entities that need version-based concurrency control
// Embed this in your model like:
//
//	type Product struct {
//	    OptimisticLockModel
//	    Name  string
//	    Stock int
//	}
type OptimisticLockModel struct {
	BaseModel
	Version int `gorm:"default:1;not null" json:"version"`
}

// VersionedEntity interface for entities with optimistic locking
type VersionedEntity interface {
	GetVersion() int
	SetVersion(version int)
	IncrementVersion()
	GetID() uint
}

// GetVersion returns the current version
func (m *OptimisticLockModel) GetVersion() int {
	return m.Version
}

// SetVersion sets the version
func (m *OptimisticLockModel) SetVersion(version int) {
	m.Version = version
}

// IncrementVersion increments the version
func (m *OptimisticLockModel) IncrementVersion() {
	m.Version++
}

// GetID returns the entity ID
func (m *OptimisticLockModel) GetID() uint {
	return m.ID
}
