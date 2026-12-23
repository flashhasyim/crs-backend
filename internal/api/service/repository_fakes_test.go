package service

import (
	"context"
	"errors"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	"github.com/CRS-Project/crs-backend/internal/pkg/meta"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type fakeUserRepository struct {
	byID        map[string]entity.User
	byEmail     map[string]entity.User
	updateCount int
	updateErr   error
}

func newFakeUserRepository(users ...entity.User) *fakeUserRepository {
	repo := &fakeUserRepository{
		byID:    make(map[string]entity.User),
		byEmail: make(map[string]entity.User),
	}
	for _, user := range users {
		repo.byID[user.ID.String()] = user
		repo.byEmail[user.Email] = user
	}
	return repo
}

func (f *fakeUserRepository) Create(ctx context.Context, tx *gorm.DB, user entity.User, preloads ...string) (entity.User, error) {
	if f.byID == nil {
		f.byID = make(map[string]entity.User)
	}
	if f.byEmail == nil {
		f.byEmail = make(map[string]entity.User)
	}
	f.byID[user.ID.String()] = user
	f.byEmail[user.Email] = user
	return user, nil
}

func (f *fakeUserRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.User, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeUserRepository) GetById(ctx context.Context, tx *gorm.DB, userId string, preloads ...string) (entity.User, error) {
	if f.byID != nil {
		if user, ok := f.byID[userId]; ok {
			return user, nil
		}
	}
	return entity.User{}, errors.New("user not found")
}

func (f *fakeUserRepository) GetByEmail(ctx context.Context, tx *gorm.DB, email string, preloads ...string) (entity.User, error) {
	if f.byEmail != nil {
		if user, ok := f.byEmail[email]; ok {
			return user, nil
		}
	}
	return entity.User{}, errors.New("user not found")
}

func (f *fakeUserRepository) GetContractorByPackage(ctx context.Context, tx *gorm.DB, packageId string, preloads ...string) (entity.User, error) {
	return entity.User{}, errors.New("not implemented")
}

func (f *fakeUserRepository) Update(ctx context.Context, tx *gorm.DB, user entity.User, preloads ...string) (entity.User, error) {
	f.updateCount++
	if f.updateErr != nil {
		return entity.User{}, f.updateErr
	}
	if f.byID == nil {
		f.byID = make(map[string]entity.User)
	}
	if f.byEmail == nil {
		f.byEmail = make(map[string]entity.User)
	}
	f.byID[user.ID.String()] = user
	f.byEmail[user.Email] = user
	return user, nil
}

func (f *fakeUserRepository) Delete(ctx context.Context, tx *gorm.DB, user entity.User) error {
	return nil
}

type fakeUserDisciplineRepository struct {
	disciplines map[string]entity.UserDiscipline
}

func (f *fakeUserDisciplineRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.UserDiscipline, error) {
	return nil, nil
}

func (f *fakeUserDisciplineRepository) GetAllNotAdminAndContractor(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.UserDiscipline, error) {
	return nil, nil
}

func (f *fakeUserDisciplineRepository) FindAll(ctx context.Context, tx *gorm.DB, preloads ...string) ([]entity.UserDiscipline, error) {
	return nil, nil
}

func (f *fakeUserDisciplineRepository) GetByID(ctx context.Context, tx *gorm.DB, userDisciplineId string, preloads ...string) (entity.UserDiscipline, error) {
	if f.disciplines != nil {
		if discipline, ok := f.disciplines[userDisciplineId]; ok {
			return discipline, nil
		}
	}
	id, _ := uuid.Parse(userDisciplineId)
	return entity.UserDiscipline{
		ID:      id,
		Name:    "Test Discipline",
		Initial: "TD",
	}, nil
}

func (f *fakeUserDisciplineRepository) GetContractorDiscipline(ctx context.Context, tx *gorm.DB) (entity.UserDiscipline, error) {
	return entity.UserDiscipline{}, errors.New("not implemented")
}

type fakePackageRepository struct {
	byID map[string]entity.Package
}

func newFakePackageRepository(pkgs ...entity.Package) *fakePackageRepository {
	repo := &fakePackageRepository{byID: make(map[string]entity.Package)}
	for _, pkg := range pkgs {
		repo.byID[pkg.ID.String()] = pkg
	}
	return repo
}

func (f *fakePackageRepository) GetByID(ctx context.Context, tx *gorm.DB, pkgID string, preloads ...string) (entity.Package, error) {
	if pkg, ok := f.byID[pkgID]; ok {
		return pkg, nil
	}
	return entity.Package{}, errors.New("package not found")
}

func (f *fakePackageRepository) GetByName(ctx context.Context, tx *gorm.DB, pkgName string, preloads ...string) (entity.Package, error) {
	return entity.Package{}, errors.New("not implemented")
}

func (f *fakePackageRepository) Create(ctx context.Context, tx *gorm.DB, pkg entity.Package, preloads ...string) (entity.Package, error) {
	return entity.Package{}, errors.New("not implemented")
}

func (f *fakePackageRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.Package, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakePackageRepository) GetAllNoPag(ctx context.Context, tx *gorm.DB, preloads ...string) ([]entity.Package, error) {
	return nil, nil
}

func (f *fakePackageRepository) Update(ctx context.Context, tx *gorm.DB, pkg entity.Package, preloads ...string) (entity.Package, error) {
	return entity.Package{}, errors.New("not implemented")
}

func (f *fakePackageRepository) Delete(ctx context.Context, tx *gorm.DB, pkg entity.Package, preloads ...string) error {
	return nil
}

type fakeDocumentRepository struct {
	byID map[string]entity.Document
}

func newFakeDocumentRepository(docs ...entity.Document) *fakeDocumentRepository {
	repo := &fakeDocumentRepository{byID: make(map[string]entity.Document)}
	for _, doc := range docs {
		repo.byID[doc.ID.String()] = doc
	}
	return repo
}

func (f *fakeDocumentRepository) GetByID(ctx context.Context, tx *gorm.DB, documentID string, preloads ...string) (entity.Document, error) {
	if doc, ok := f.byID[documentID]; ok {
		return doc, nil
	}
	return entity.Document{}, errors.New("document not found")
}

func (f *fakeDocumentRepository) Create(ctx context.Context, tx *gorm.DB, document entity.Document, preloads ...string) (entity.Document, error) {
	if document.ID == uuid.Nil {
		document.ID = uuid.New()
	}
	if f.byID == nil {
		f.byID = make(map[string]entity.Document)
	}
	f.byID[document.ID.String()] = document
	return document, nil
}

func (f *fakeDocumentRepository) GetAll(ctx context.Context, tx *gorm.DB, packageId string, metaReq meta.Meta, preloads ...string) ([]entity.Document, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDocumentRepository) Delete(ctx context.Context, tx *gorm.DB, document entity.Document, preloads ...string) error {
	return nil
}

func (f *fakeDocumentRepository) Update(ctx context.Context, tx *gorm.DB, document entity.Document, preloads ...string) (entity.Document, error) {
	return document, nil
}

type fakeCommentRepository struct {
	byID map[string]entity.Comment
}

func newFakeCommentRepository(comments ...entity.Comment) *fakeCommentRepository {
	repo := &fakeCommentRepository{byID: make(map[string]entity.Comment)}
	for _, comment := range comments {
		repo.byID[comment.ID.String()] = comment
	}
	return repo
}

func (f *fakeCommentRepository) Create(ctx context.Context, tx *gorm.DB, comment entity.Comment, preloads ...string) (entity.Comment, error) {
	if comment.ID == uuid.Nil {
		comment.ID = uuid.New()
	}
	if f.byID == nil {
		f.byID = make(map[string]entity.Comment)
	}
	f.byID[comment.ID.String()] = comment
	return comment, nil
}

func (f *fakeCommentRepository) GetByID(ctx context.Context, tx *gorm.DB, commentID string, preloads ...string) (entity.Comment, error) {
	if comment, ok := f.byID[commentID]; ok {
		return comment, nil
	}
	return entity.Comment{}, errors.New("comment not found")
}

func (f *fakeCommentRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.Comment, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeCommentRepository) GetAllByDocumentID(ctx context.Context, tx *gorm.DB, documentId string, metaReq meta.Meta, preloads ...string) ([]entity.Comment, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeCommentRepository) GetAllByDisciplineListDocumentID(ctx context.Context, tx *gorm.DB, disciplineListDocumentId string, metaReq meta.Meta, preloads ...string) ([]entity.Comment, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeCommentRepository) GetAllByReplyID(ctx context.Context, tx *gorm.DB, replyId string, metaReq meta.Meta, preloads ...string) ([]entity.Comment, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeCommentRepository) Update(ctx context.Context, tx *gorm.DB, comment entity.Comment, preloads ...string) error {
	return nil
}

func (f *fakeCommentRepository) Delete(ctx context.Context, tx *gorm.DB, comment entity.Comment, preloads ...string) error {
	return nil
}

func (f *fakeCommentRepository) DeleteByDisciplineListDocumentID(ctx context.Context, tx *gorm.DB, disciplineListDocumentID []string) error {
	return nil
}

type fakeDisciplineGroupRepository struct {
	byID map[string]entity.DisciplineGroup
}

func newFakeDisciplineGroupRepository(groups ...entity.DisciplineGroup) *fakeDisciplineGroupRepository {
	repo := &fakeDisciplineGroupRepository{byID: make(map[string]entity.DisciplineGroup)}
	for _, group := range groups {
		repo.byID[group.ID.String()] = group
	}
	return repo
}

func (f *fakeDisciplineGroupRepository) Create(ctx context.Context, tx *gorm.DB, disciplineGroup entity.DisciplineGroup, preloads ...string) (entity.DisciplineGroup, error) {
	if disciplineGroup.ID == uuid.Nil {
		disciplineGroup.ID = uuid.New()
	}
	if f.byID == nil {
		f.byID = make(map[string]entity.DisciplineGroup)
	}
	f.byID[disciplineGroup.ID.String()] = disciplineGroup
	return disciplineGroup, nil
}

func (f *fakeDisciplineGroupRepository) GetAll(ctx context.Context, tx *gorm.DB, packageId string, metaReq meta.Meta, preloads ...string) ([]entity.DisciplineGroup, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDisciplineGroupRepository) GetByID(ctx context.Context, tx *gorm.DB, disciplineGroupID string, preloads ...string) (entity.DisciplineGroup, error) {
	if group, ok := f.byID[disciplineGroupID]; ok {
		return group, nil
	}
	return entity.DisciplineGroup{}, errors.New("discipline group not found")
}

func (f *fakeDisciplineGroupRepository) Update(ctx context.Context, tx *gorm.DB, disciplineGroup entity.DisciplineGroup, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineGroupRepository) Delete(ctx context.Context, tx *gorm.DB, disciplineGroup entity.DisciplineGroup, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineGroupRepository) Statistic(ctx context.Context, tx *gorm.DB, packageId string) (dto.DisciplineGroupStatistic, error) {
	return dto.DisciplineGroupStatistic{}, nil
}

type fakeDisciplineGroupConsolidatorRepository struct {
	consolidators []entity.DisciplineGroupConsolidator
	byID          map[string]entity.DisciplineGroupConsolidator
}

func newFakeDisciplineGroupConsolidatorRepository(consolidators ...entity.DisciplineGroupConsolidator) *fakeDisciplineGroupConsolidatorRepository {
	repo := &fakeDisciplineGroupConsolidatorRepository{
		consolidators: consolidators,
		byID:          make(map[string]entity.DisciplineGroupConsolidator),
	}
	for _, c := range consolidators {
		repo.byID[c.ID.String()] = c
	}
	return repo
}

func (f *fakeDisciplineGroupConsolidatorRepository) Create(ctx context.Context, tx *gorm.DB, disciplineGroupConsolidator entity.DisciplineGroupConsolidator, preloads ...string) (entity.DisciplineGroupConsolidator, error) {
	return entity.DisciplineGroupConsolidator{}, errors.New("not implemented")
}

func (f *fakeDisciplineGroupConsolidatorRepository) CreateBulk(ctx context.Context, tx *gorm.DB, disciplineGroupConsolidator []entity.DisciplineGroupConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.DisciplineGroupConsolidator, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) GetAllConsolidator(ctx context.Context, tx *gorm.DB, search, disciplineGroupId string, preloads ...string) ([]entity.DisciplineGroupConsolidator, error) {
	return f.consolidators, nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) GetByID(ctx context.Context, tx *gorm.DB, disciplineGroupConsolidatorID string, preloads ...string) (entity.DisciplineGroupConsolidator, error) {
	if consolidator, ok := f.byID[disciplineGroupConsolidatorID]; ok {
		return consolidator, nil
	}
	return entity.DisciplineGroupConsolidator{}, errors.New("discipline group consolidator not found")
}

func (f *fakeDisciplineGroupConsolidatorRepository) GetByUserID(ctx context.Context, tx *gorm.DB, userID string, preloads ...string) ([]entity.DisciplineGroupConsolidator, error) {
	return nil, nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) Update(ctx context.Context, tx *gorm.DB, disciplineGroupConsolidator entity.DisciplineGroupConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) Delete(ctx context.Context, tx *gorm.DB, disciplineGroupConsolidator entity.DisciplineGroupConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) DeleteByID(ctx context.Context, tx *gorm.DB, id string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) DeleteByUserID(ctx context.Context, tx *gorm.DB, userID string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) DeleteByDisciplineGroupID(ctx context.Context, tx *gorm.DB, disciplineGroupID string) error {
	return nil
}

func (f *fakeDisciplineGroupConsolidatorRepository) DeleteBulk(ctx context.Context, tx *gorm.DB, disciplineGroupConcolidatorIDs []string) error {
	return nil
}

type fakeDisciplineListDocumentRepository struct {
	byID map[string]entity.DisciplineListDocument
}

func newFakeDisciplineListDocumentRepository(dlds ...entity.DisciplineListDocument) *fakeDisciplineListDocumentRepository {
	repo := &fakeDisciplineListDocumentRepository{byID: make(map[string]entity.DisciplineListDocument)}
	for _, dld := range dlds {
		repo.byID[dld.ID.String()] = dld
	}
	return repo
}

func (f *fakeDisciplineListDocumentRepository) Create(ctx context.Context, tx *gorm.DB, disciplineListDocument entity.DisciplineListDocument, preloads ...string) (entity.DisciplineListDocument, error) {
	if disciplineListDocument.ID == uuid.Nil {
		disciplineListDocument.ID = uuid.New()
	}
	if f.byID == nil {
		f.byID = make(map[string]entity.DisciplineListDocument)
	}
	f.byID[disciplineListDocument.ID.String()] = disciplineListDocument
	return disciplineListDocument, nil
}

func (f *fakeDisciplineListDocumentRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.DisciplineListDocument, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDisciplineListDocumentRepository) GetAllByDisciplineGroupID(ctx context.Context, tx *gorm.DB, disciplineGroupId string, metaReq meta.Meta, preloads ...string) ([]entity.DisciplineListDocument, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDisciplineListDocumentRepository) GetByID(ctx context.Context, tx *gorm.DB, disciplineListDocumentID string, preloads ...string) (entity.DisciplineListDocument, error) {
	if dld, ok := f.byID[disciplineListDocumentID]; ok {
		return dld, nil
	}
	return entity.DisciplineListDocument{}, errors.New("discipline list document not found")
}

func (f *fakeDisciplineListDocumentRepository) Update(ctx context.Context, tx *gorm.DB, disciplineListDocument entity.DisciplineListDocument, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineListDocumentRepository) Delete(ctx context.Context, tx *gorm.DB, disciplineListDocument entity.DisciplineListDocument, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineListDocumentRepository) DeleteByDisciplineGroupID(ctx context.Context, tx *gorm.DB, disciplineGroupID string, preloads ...string) error {
	return nil
}

type fakeDisciplineListDocumentConsolidatorRepository struct{}

func (f *fakeDisciplineListDocumentConsolidatorRepository) Create(ctx context.Context, tx *gorm.DB, disciplineListDocumentConsolidator entity.DisciplineListDocumentConsolidator, preloads ...string) (entity.DisciplineListDocumentConsolidator, error) {
	return entity.DisciplineListDocumentConsolidator{}, errors.New("not implemented")
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) CreateBulk(ctx context.Context, tx *gorm.DB, disciplineListDocumentConsolidator []entity.DisciplineListDocumentConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) GetAll(ctx context.Context, tx *gorm.DB, metaReq meta.Meta, preloads ...string) ([]entity.DisciplineListDocumentConsolidator, meta.Meta, error) {
	return nil, metaReq, nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) GetByID(ctx context.Context, tx *gorm.DB, disciplineListDocumentConsolidatorID string, preloads ...string) (entity.DisciplineListDocumentConsolidator, error) {
	return entity.DisciplineListDocumentConsolidator{}, errors.New("not implemented")
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) Update(ctx context.Context, tx *gorm.DB, disciplineListDocumentConsolidator entity.DisciplineListDocumentConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) Delete(ctx context.Context, tx *gorm.DB, disciplineListDocumentConsolidator entity.DisciplineListDocumentConsolidator, preloads ...string) error {
	return nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) DeleteByDisciplineListDocumentID(ctx context.Context, tx *gorm.DB, disciplineListDocumentID []string) error {
	return nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) DeleteByDisciplineGroupConsolidatorID(ctx context.Context, tx *gorm.DB, disciplineGroupIDs []string) error {
	return nil
}

func (f *fakeDisciplineListDocumentConsolidatorRepository) DeleteBulk(ctx context.Context, tx *gorm.DB, disciplineListDocumentConcolidatorIDs []string) error {
	return nil
}
