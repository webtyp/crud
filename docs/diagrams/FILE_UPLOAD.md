# File Upload: Create With a Raw File, Download, Delete

An entity with one file field (its kind is `input.ImageFile`, `input.ScanFile`…, anything with `ValidateFile` and `MaxBytes`) is created by sending the file itself.
It is read by module authors who add a photo, logo or scanned document to an entity, and by whoever wires the files store of an app.

```mermaid
flowchart TD
    A["1. body = the raw file, query = the record's other fields"] --> B{"2. larger than MaxBytes?"}
    B -->|yes| X1["400 ErrFileTooLarge: nothing stored"]
    B -->|no| C{"3. ValidateFile: type read from the bytes"}
    C -->|"not allowed"| X2["400 ErrFileRejected: nothing stored"]
    C -->|allowed| D["4. server mints the key: NewID + extension; sets _type and _size when declared"]
    D --> E{"5. record valid, rule answers?"}
    E -->|no| X3["error: nothing stored"]
    E -->|yes| F["6. write the file, then insert the record"]
    F -->|"insert fails"| G["remove the file: no orphan"]
    F -->|ok| H["7. answer the record, publish after the commit"]
    H --> R["download: entity_file read with ?id= → bytes, Content-Type, nosniff, inline"]
    H --> DEL["delete of the record → file removed after the commit"]
```

## Walkthrough

1. The client sends one file per request as the body; the record's own fields travel in the query (`router.QueryReader(ctx.RawQuery())`), never `multipart`.
2. A body larger than the field's `MaxBytes()` is refused with `ErrFileTooLarge`.
3. The field kind's `ValidateFile` reads the type from the first bytes; the client's `Content-Type` is never trusted. A type outside the allowlist is `ErrFileRejected`.
4. The key is minted by the server (`Store.NewID()` + the detected extension): the client never names a path, so it cannot overwrite another file or climb folders. When the entity declares `<field>_type` (text) and `<field>_size` (int64), they are filled.
5. The record is validated like any Create, then the entity's Create rule runs inside the transaction.
6. The record goes through the same `createOne` as any Create (key, stamps, rule, external calls, insert). The file is written right before the insert, after the rule accepted the record; if the insert fails, the file is removed. A retry with an id that already exists answers the stored record and writes nothing.
7. The record is answered as any Create. The download is a separate operation, `<entity>_file` (`crud.FileOperationSuffix`) with the entity's Read permission; deleting the record removes its file once the delete has committed.
