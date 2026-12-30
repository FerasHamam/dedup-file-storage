package files

type File struct {
	id          string
	hash        string
	name        string
	size        int64
	contentType string
	createdAt   string
	updatedAt   string
	storageType StorageType
	status      Status
}

type StorageType string

const (
	HDFS      StorageType = "HDFS"
	SEAWEEDFS StorageType = "SEAWEEDFS"
)

type Status string

const (
	IN_PROGRESS Status = "IN_PROGRESS"
	DELETED     Status = "DELETED"
	DONE        Status = "DONE"
	FAILED      Status = "FAILED"
)

// Constructor

func NewFile(name string, hash string, contentType string, size int64, storageType StorageType) *File {
	status := DONE
	return &File{
		hash:        hash,
		name:        name,
		contentType: contentType,
		size:        size,
		storageType: storageType,
		status:      status,
	}
}

func RestoreFile(id string,
	hash string,
	name string,
	size int64,
	contentType string,
	createdAt string,
	updatedAt string,
	storageType StorageType,
	status Status) *File {
	return &File{
		id:          id,
		name:        name,
		size:        size,
		contentType: contentType,
		createdAt:   createdAt,
		updatedAt:   updatedAt,
		storageType: storageType,
		status:      status,
		hash:        hash,
	}
}

// Public

func (f *File) GetID() string {
	return f.id
}

func (f *File) GetName() string {
	return f.name
}

func (f *File) GetSize() int64 {
	return f.size
}

func (f *File) GetContentType() string {
	return f.contentType
}

func (f *File) GetStorageType() StorageType {
	return f.storageType
}

func (f *File) GetStatus() Status {
	return f.status
}

func (f *File) GetCreatedAt() string {
	return f.createdAt
}

func (f *File) GetUpdatedAt() string {
	return f.updatedAt
}

func (f *File) GetHash() string {
	return f.hash
}
