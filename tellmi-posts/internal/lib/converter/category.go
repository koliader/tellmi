package converter

import (
	"sync"

	db "github.com/koliader/tellmi-posts/internal/store/db/sqlc"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

func ConvertCategory(category db.Category) *pb.Category {
	// IsFallback goes through a nil check rather than a dereference: the column is
	// nullable, and every row that is not the reserved one reads NULL.
	fallback := category.IsFallback != nil && *category.IsFallback
	return &pb.Category{
		Id:         category.ID,
		Name:       category.Name,
		Color:      category.Color,
		IsFallback: fallback,
	}
}

var categoriesPool = sync.Pool{
	New: func() interface{} {
		return &db.Category{}
	},
}

func ConvertCategories(categories []db.Category) []*pb.Category {
	converted := make([]*pb.Category, 0, len(categories))
	for _, category := range categories {
		c := categoriesPool.Get().(*db.Category)
		*c = category
		converted = append(converted, ConvertCategory(*c))
		categoriesPool.Put(c)
	}
	return converted
}
