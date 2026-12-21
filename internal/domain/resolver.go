package domain

import (
	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// Resolver предоставляет доступ к linked semantic.Resource по identity.ID
// (DEV-005 §9.1). Используется проекторами для разрешения ссылок
// на связанные ресурсы.
type Resolver interface {
	// Resolve возвращает Resource по ID или доменную ошибку CodeNotFound.
	Resolve(id identity.ID) (*semantic.Resource, error)
}

// InMemoryResolver — простейшая реализация Resolver для прототипа:
// хранит зарегистрированные ресурсы в памяти.
//
// Ограничения текущей реализации:
//   - Resolver хранит и возвращает указатели на Resource без копирования
//     и клонирования; вызывающий код отвечает за отсутствие конкурентной
//     модификации зарегистрированных ресурсов. Потокобезопасность не
//     обеспечивается и пока не требуется.
//   - Resolver не создаёт и не изменяет ID ресурсов.
type InMemoryResolver struct {
	resources map[identity.ID]*semantic.Resource
}

// NewInMemoryResolver создаёт пустой InMemoryResolver.
func NewInMemoryResolver() *InMemoryResolver {
	return &InMemoryResolver{
		resources: make(map[identity.ID]*semantic.Resource),
	}
}

// Add регистрирует Resource в Resolver.
//
// Отклоняет nil Resource и Resource с нулевым ID (ошибка CodeInvalid).
// Повторная регистрация того же ID заменяет ранее зарегистрированный
// Resource.
func (r *InMemoryResolver) Add(res *semantic.Resource) error {
	if res == nil {
		return domainerrors.New(domainerrors.CodeInvalid, "domain: Resolver.Add: Resource не может быть nil")
	}
	if res.ID().IsZero() {
		return domainerrors.New(domainerrors.CodeInvalid, "domain: Resolver.Add: Resource не имеет валидного ID")
	}
	r.resources[res.ID()] = res
	return nil
}

// Resolve возвращает зарегистрированный Resource по ID.
//
// Нулевой ID отклоняется ошибкой CodeInvalid.
// Если ресурс не зарегистрирован — ошибка CodeNotFound.
func (r *InMemoryResolver) Resolve(id identity.ID) (*semantic.Resource, error) {
	if id.IsZero() {
		return nil, domainerrors.New(domainerrors.CodeInvalid, "domain: Resolver.Resolve: ID не может быть нулевым")
	}
	res, ok := r.resources[id]
	if !ok {
		return nil, domainerrors.Newf(domainerrors.CodeNotFound, "domain: Resolver.Resolve: ресурс %s не найден", id)
	}
	return res, nil
}
