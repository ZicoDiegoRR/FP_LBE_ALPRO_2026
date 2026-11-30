package model

type Document struct {
	ID            int64  `json:"id"`
	OwnerID       int64  `json:"owner_id"`
	Category      string `json:"category"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	OriginalName  string `json:"original_name"`
	StorageKey    string `json:"-"`
	MimeType      string `json:"mime_type"`
	SizeBytes     int64  `json:"size_bytes"`
	SHA256        string `json:"sha256"`
	EncryptionAlg string `json:"encryption_alg"`
	CipherMode    string `json:"cipher_mode"`
	FormatVersion int    `json:"format_version"`
	KeyVersion    string `json:"key_version"`
	WrappedDEK    []byte `json:"-"`
	DEKNonce      []byte `json:"-"`
	FileNonce     []byte `json:"-"`
	CreatedAt     string `json:"created_at"`
}

type DocumentAuditLog struct {
	ID           int64  `json:"id"`
	DocumentID   int64  `json:"document_id"`
	ActorID      int64  `json:"actor_id"`
	ActorEmail   string `json:"actor_email,omitempty"`
	Action       string `json:"action"`
	TargetRoomID *int64 `json:"target_room_id,omitempty"`
	IPAddress    string `json:"ip_address"`
	CreatedAt    string `json:"created_at"`
}

type UserKeypair struct {
	UserID              int64
	PublicKey           []byte
	EncryptedPrivateKey []byte
	PrivNonce           []byte
	KDFSalt             []byte
	CreatedAt           string
}

type ShareRequest struct {
	ID                     int64  `json:"id"`
	DocumentID             int64  `json:"document_id"`
	DocumentTitle          string `json:"document_title,omitempty"`
	DocumentMime           string `json:"document_mime,omitempty"`
	OwnerID                int64  `json:"owner_id"`
	OwnerEmail             string `json:"owner_email,omitempty"`
	RequesterID            int64  `json:"requester_id"`
	RequesterEmail         string `json:"requester_email,omitempty"`
	Status                 string `json:"status"`
	Note                   string `json:"note"`
	WrappedDEKForRecipient []byte `json:"-"`
	ShareNonce             []byte `json:"-"`
	SharePackageText       string `json:"share_package_text,omitempty"`
	AccessCodeHash         string `json:"-"`
	ReviewedAt             string `json:"reviewed_at,omitempty"`
	RevokedAt              string `json:"revoked_at,omitempty"`
	CreatedAt              string `json:"created_at"`
}
