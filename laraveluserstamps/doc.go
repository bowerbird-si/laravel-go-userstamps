// Package laraveluserstamps integrates github.com/bowerbird-si/laravel-go-userstamps
// with Laravel for Go (go.laravel.com v0.3.0).
//
// It provides:
//   - Model hook helpers ([Creating], [Updating], [Deleting]) for
//     go.laravel.com/model's CreatingHook, UpdatingHook, and DeletingHook;
//   - Soft-delete lifecycle helpers ([SoftDelete], [Restore], [ForceDelete], [Trashed]);
//   - Bulk query helpers ([Query], [WithTrashed], [WithoutTrashed], [OnlyTrashed],
//     [UpdateWithUserstamps], [DeleteWithUserstamps]);
//   - Relationship loaders ([Creator], [Editor], [Destroyer]) alongside native
//     model:"belongs_to,foreign_key=..." tags;
//   - Schema Blueprint migration helpers ([Userstamps], [UserstampSoftDeletes],
//     [DropUserstamps], [DropUserstampSoftDeletes], and UUID variants);
//   - Application-scoped ([New], [Service]) and context-scoped ([WithResolver],
//     [ActingAs], [AsGuest], [WithoutUserstamping]) controls backed by
//     go.laravel.com/auth.ID(ctx) by default.
//
// Upstream: https://github.com/mattiverse/Laravel-Userstamps (wildside/userstamps 4.0.0, MIT).
package laraveluserstamps
