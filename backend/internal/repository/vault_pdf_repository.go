package repository

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"pmo-backend/internal/model"
)

// UpdateSignedPDF mencatat metadata tanda tangan digital serta path file PDF tertandatangani terenkripsi.
func (r *VaultRepository) UpdateSignedPDF(fileID uint, signatureHex string, signedEncryptedPath string) error {
	now := time.Now()
	return r.db.Model(&model.VaultFile{}).Where("id = ?", fileID).Updates(map[string]interface{}{
		"is_signed":             true,
		"signature_hex":         signatureHex,
		"signed_at":             &now,
		"signed_encrypted_path": signedEncryptedPath,
	}).Error
}

// GetUserByUsername mengambil data pengguna berdasarkan username untuk mencocokkan kunci publik penandatangan PDF.
func (r *VaultRepository) GetUserByUsername(username string) (*model.User, error) {
	var user model.User
	err := r.db.Where("username = ?", username).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}
