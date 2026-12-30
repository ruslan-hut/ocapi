## API v1 Description

### Authentication
To make requests to the API, you need to provide Bearer token in the `Authorization` header.

```
Authorization: Bearer your-api-key
```

OCAPI supports two ways of token storage:
1. **Configuration file** - in the `listen.key` field
2. **OpenCart database** - in the `oc_api` table (managed via OpenCart admin panel)

```yaml
listen:
  bind_ip: 127.0.0.1
  port: 9800
  key: api-key        # API key for the OCAPI service
```

**Token Caching:**
- Validated tokens are cached for 1 hour to reduce database lookups
- If a token is revoked in the database, it may remain valid for up to 1 hour
- Server restart clears the token cache

**Unauthenticated Endpoints:**
- `GET /health` - Health check endpoint (no authentication required)

### Health Check
- **Endpoint:** `/health`
- **Method:** `GET`
- **Description:** Returns service health status. Does not require authentication.
- **Response:**
  ```json
  {"status":"ok"}
  ```

### Product Management

#### Update or Create Product
- **Endpoint:** `/api/v1/product`
- **Method:** `POST`
- **Description:** Updates the details of a specific product. If product is not found, it will be created.
- **Request Body:**
  ```json
  {
    "data": [
        {
            "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
            "article": "scMUSE",
            "quantity": 6,
            "price": 25,
            "active": true,
            "categories": ["29b666d4-bc22-11ee-b7b4-00155d018000"]
        }
    ]
  }
  ```
- **Response:**
  ```json
  {
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

#### Custom Fields
Use the `custom_fields` array to update additional product columns that are not part of the standard request body. This is useful for fields like `sku`, `upc`, `ean`, `jan`, `isbn`, `mpn`, `location`, or any other column in the `product` table.

- **Structure:**
  ```json
  {
    "field_name": "column_name",
    "field_value": "value"
  }
  ```

- **Example:**
  ```json
  {
    "data": [
        {
            "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
            "article": "scMUSE",
            "quantity": 6,
            "price": 25,
            "active": true,
            "categories": ["29b666d4-bc22-11ee-b7b4-00155d018000"],
            "custom_fields": [
                {"field_name": "sku", "field_value": "SKU-12345"},
                {"field_name": "ean", "field_value": "4006381333931"},
                {"field_name": "location", "field_value": "Warehouse A"}
            ]
        }
    ]
  }
  ```

- **Default fields:** `sku`, `upc`, `ean`, `jan`, `isbn`, `mpn`, `location`
- **Additional fields:** Can be configured in `config.yml` under `product.custom_fields`

#### Update or Add Product Description
- **Endpoint:** `/api/v1/product/description`
- **Method:** `POST`
- **Description:** Updates the description of a specific product.
- **Request Body:**
  ```json
    {
    "data": [
            {
                "language_id": 1,
                "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
                "name": "Spa candle MUSE, 30 g",
                "description": "The candle is made of natural soy wax. The aroma of the candle is a combination of the scents of the forest and the sea. The candle is packed in a beautiful gift box.",
                "update_description": "true"  
            }
        ]
    }
  ```
  The body parameter `update_description` is to control whether the description should be updated or added.
  If the parameter is set to `false`, the description will be added only if it doesn't already exist.
  If the parameter is omitted, it defaults to `false`. If set to `true`, the description will be added or updated.

#### Sync Product Special Prices
- **Endpoint:** `/api/v1/product/special/sync`
- **Method:** `POST`
- **Description:** Full replacement of customer group special prices. For every product in `data`, all `product_special` rows of the groups listed in `groups` are deleted and the rows from the request are inserted. Rows of other groups (e.g. entered manually in the admin) are kept. Several rows per product × group are allowed: a base price (`priority` 2, no dates) and non-overlapping dated intervals (`priority` 1). Every `group_id` in `data` must be listed in `groups`. Unknown `product_uid` values are skipped and reported. After writing, the OpenCart file cache of product blocks is cleared (`cache.path` in config).
- **Request Body:**
  ```json
  {
    "groups": [3, 4],
    "data": [
      {
        "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
        "group_id": 3,
        "price": 100.00,
        "priority": 2,
        "date_start": "",
        "date_end": ""
      },
      {
        "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
        "group_id": 3,
        "price": 80.00,
        "priority": 1,
        "date_start": "2026-10-19T14:00:00",
        "date_end": "2026-10-19T18:00:01"
      }
    ]
  }
  ```
  Dates `date_start`/`date_end` are the shop's local wall-clock time `YYYY-MM-DDTHH:MM:SS` **without** timezone offset or `Z` (also accepted: `YYYY-MM-DD HH:MM:SS`, `YYYY-MM-DD`). They are stored as is, without timezone conversion; the site compares them with `NOW()` in the shop timezone. An empty value, `0000-00-00...` or the 1C empty date `0001-01-01T00:00:00` means "no bound". `date_end` is exclusive.
- **Response:** number of inserted (`written`) and deleted (`deleted`) rows and skipped product UIDs.
  ```json
  {
    "data": {
      "written": 2,
      "deleted": 1,
      "skipped_products": [],
      "skipped_customers": []
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-10-19T12:09:32Z"
  }
  ```
  The legacy endpoint `/api/v1/product/special` (upsert of a single row per product × group) is kept until the accounting system switches to sync.

#### Sync Product Discount Limits
- **Endpoint:** `/api/v1/product/discount-limit/sync`
- **Method:** `POST`
- **Description:** Sets the maximum total discount of the listed products in percent of the regular price (`product.discount_limit`). Products not listed are not changed. Unknown `product_uid` values are skipped, logged and reported; the rest of the request is written. When a limit changes, the OpenCart file cache of product blocks is cleared (`cache.path` in config).
- **Request Body:**
  ```json
  {
    "data": [
      {"product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000", "limit": "5.00"},
      {"product_uid": "02bc1ea8-70d3-11ef-b7f7-00155d018000", "limit": null}
    ]
  }
  ```
  `limit` is a string from `"0"` to `"100"` with up to 2 decimals, or `null`: `null` means no limit, `"0"` means order thresholds and coupons give the product nothing. A missing `limit` or an invalid value is `400` and nothing is written. If a product is repeated, its last row is used.
- **Response:** `written` is the number of products whose limit has changed (0 when the same request is repeated).
  ```json
  {
    "data": {
      "written": 2,
      "deleted": 0,
      "skipped_products": [],
      "skipped_customers": []
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-12-29T12:09:32Z"
  }
  ```

### Order Discounts

#### Sync Order Sum Thresholds
- **Endpoint:** `/api/v1/discount/order/sync`
- **Method:** `POST`
- **Description:** Full replacement of the order sum discount thresholds in the site settings (`setting`, `code = total_discount`, `store_id = 0`). Only rules with program `summ_current_order` and type `precent` (the site's spelling) are replaced; `accumulation` and `fixed_summ` rules and all other settings are kept.
- **Request Body:**
  ```json
  {
    "data": [
      {"group": "all", "percent": "3.00", "from_sum": "3000.00"},
      {"group": "all", "percent": "5.00", "from_sum": "10000.00"},
      {"group": "3", "percent": "7.00", "from_sum": "5000.00"}
    ]
  }
  ```
  - `group` — `all`, `guests` or a customer group number;
  - `percent` — a string from `"0"` to `"100"`, up to 2 decimals;
  - `from_sum` — a string, order sum in the site currency including tax, up to 4 decimals. The upper bound is the next threshold of the same group; the last one gets `99999999999`.

  An empty `data`, a repeated `group` + `from_sum` pair (`3000` and `3000.00` are equal) or an invalid value is `400`, the settings stay as they were.

  The names of the setting keys (`incentive_program` or `total_discount_incentive_program`, etc.) are taken from the existing settings. If the site has no `total_discount` settings yet, the response has `success: false`: save the module settings in the admin first.
- **Response:** `written` — thresholds stored, `deleted` — previous thresholds replaced.
  ```json
  {
    "data": {
      "written": 3,
      "deleted": 2,
      "skipped_products": [],
      "skipped_customers": []
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-12-29T12:09:32Z"
  }
  ```

#### Sync Group Price Thresholds
- **Endpoint:** `/api/v1/discount/group-price/sync`
- **Method:** `POST`
- **Description:** Full replacement of the cart sum thresholds from which customers get customer group prices. The set is stored as one site setting (`setting`, `store_id = 0`, `code` and `key` are `sum_price_tiers`, `serialized = 1`) with a JSON object "group number: sum", e.g. `{"25":7000,"26":10000}`; all other settings are kept. The thresholds are one common ladder: a customer of any listed group gets the prices of the group with the highest threshold not above the cart sum at retail prices, and retail prices below the first threshold.
- **Request Body:**
  ```json
  {
    "data": [
      {"group": "25", "from_sum": "7000.00"},
      {"group": "26", "from_sum": "10000.00"}
    ]
  }
  ```
  - `group` — a string, customer group number;
  - `from_sum` — a string, cart sum at retail prices in the site currency, greater than 0, up to 4 decimals.

  An empty `data`, a repeated `group`, a repeated `from_sum` (`7000` and `7000.00` are equal) or an invalid value is `400`. If a group does not exist in `customer_group`, the response has `success: false`. In both cases the setting stays as it was.
- **Response:** `written` — thresholds stored, `deleted` — previous thresholds replaced.
  ```json
  {
    "data": {
      "written": 2,
      "deleted": 2,
      "skipped_products": [],
      "skipped_customers": []
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-12-30T12:09:32Z"
  }
  ```

### Categories. Products Hierarchy

#### Update or Create Category
- **Endpoint:** `/api/v1/category`
- **Method:** `POST`
- **Description:** Updates category. If category is not found, it will be created.
- **Request Body:**
  ```json
  {
    "data": [
        {
            "sort_order": 0,
            "active": true,
            "parent_uid": "",
            "menu": true,
            "category_uid": "6666bc6a-a487-11e9-b6d3-00155d010d00",
            "article": ""
        }
    ]
  }
  ```

#### Update or Add Category Description
- **Endpoint:** `/api/v1/category/description`
- **Method:** `POST`
- **Description:** Updates category description.
- **Request Body:**
  ```json
  {
    "data": [
        {
            "language_id": 1,
            "category_uid": "6666bc6a-a487-11e9-b6d3-00155d010d00",
            "name": "ALL FOR EXTENSION",
            "description": "The category includes all the necessary materials for hair extension."
        }
    ]
  }
  ```

#### Get Products
- **Endpoint:** `/api/v1/product/{uid}`
- **Method:** `GET`
- **Description:** Retrieves a product data, a record from the database.
- **Response:**
  ```json
  {
    "data": [
        {
            "batch_uid": "",
            "date_added": "2024-10-24T11:52:25Z",
            "date_available": "2024-10-21T00:00:00Z",
            "date_modified": "2025-03-24T09:33:42Z",
            "ean": "",
            "height": "0.00000000",
            "image": "import/563235c5-8ab8-11ef-b7fb-00155d018000.png",
            "isbn": "",
            "jan": "",
            "length": "0.00000000",
            "length_class_id": 1,
            "location": "",
            "manufacturer_id": 0,
            "max_discount": "0.00",
            "meta_robots": "",
            "minimum": 1,
            "model": "doilon3",
            "mpn": "",
            "points": 0,
            "price": "0.0000",
            "product_id": 5970,
            "product_uid": "02bc1ea8-70d3-11ef-b7f7-00155d018000",
            "quantity": 354,
            "sku": "",
            "sort_order": 0,
            "status": 1,
            "stock_status_id": 7,
            "subtract": 1,
            "tax_class_id": 9,
            "upc": "",
            "viewed": 0,
            "weight": "0.00000000",
            "weight_class_id": 1,
            "width": "0.00000000"
        }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T09:36:34Z"
    }
    ```

### Order Management

#### Get Order by ID
- Endpoint: `/api/v1/order/{orderId}`
- Method: `GET`
- Description: Retrieves a single order with customer, shipping/payment info, products, and totals.
- Response:
  ```json
  {
    "data": [
      {
        "order_id": 10234,
        "invoice_no": "INV-000123",
        "invoice_prefix": "INV-",
        "store_id": 0,
        "store_name": "Default",
        "store_url": "https://example.com/",
        "customer_id": 501,
        "customer_group_id": 1,
        "firstname": "Jane",
        "lastname": "Doe",
        "email": "jane.doe@example.com",
        "telephone": "+1-555-1234",
        "custom_field": "",
        "payment_firstname": "Jane",
        "payment_lastname": "Doe",
        "payment_company": "",
        "payment_address_1": "123 Main St",
        "payment_address_2": "Apt 4B",
        "payment_city": "Springfield",
        "payment_postcode": "12345",
        "payment_country": "USA",
        "payment_country_id": 223,
        "payment_zone": "IL",
        "payment_zone_id": 3613,
        "payment_address_format": "",
        "payment_custom_field": "",
        "payment_method": "Credit Card",
        "payment_code": "cc",
        "shipping_firstname": "Jane",
        "shipping_lastname": "Doe",
        "shipping_company": "",
        "shipping_address_1": "123 Main St",
        "shipping_address_2": "Apt 4B",
        "shipping_city": "Springfield",
        "shipping_postcode": "12345",
        "shipping_country": "USA",
        "shipping_country_id": 223,
        "shipping_zone": "IL",
        "shipping_zone_id": 3613,
        "shipping_address_format": "",
        "shipping_custom_field": "",
        "shipping_method": "Flat Shipping Rate",
        "shipping_code": "flat.flat",
        "comment": "Please deliver after 6 PM",
        "total": 149.9,
        "order_status_id": 2,
        "affiliate_id": 0,
        "commission": 0,
        "marketing_id": 0,
        "tracking": "",
        "language_id": 1,
        "currency_id": 1,
        "currency_code": "USD",
        "currency_value": 1,
        "ip": "203.0.113.10",
        "forwarded_ip": "",
        "user_agent": "Mozilla/5.0",
        "accept_language": "en-US,en;q=0.9",
        "date_added": "2025-03-01T10:15:30Z",
        "date_modified": "2025-03-01T12:05:00Z",
        "products": [
          {
            "discount_amount": 0,
            "discount_type": "",
            "ean": "",
            "isbn": "",
            "jan": "",
            "location": "",
            "model": "SKU-001",
            "mpn": "",
            "name": "Sample Product A",
            "order_id": 10234,
            "price": 49.95,
            "product_id": 5970,
            "product_uid": "02bc1ea8-70d3-11ef-b7f7-00155d018000",
            "quantity": 1,
            "reward": 0,
            "sku": "SKU-001",
            "tax": 0,
            "total": 49.95,
            "upc": "",
            "weight": 0
          }
        ],
        "totals": [
          { "code": "sub_total", "title": "Sub-Total", "value": "129.90" },
          { "code": "shipping",  "title": "Flat Shipping Rate", "value": "20.00" },
          { "code": "total",     "title": "Total", "value": "149.90" }
        ],
        "payment": {
          "status": "paid",
          "id": "pi_3Q...",
          "amount": 149.9,
          "time": "2025-03-02T10:15:00Z"
        }
      }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

- `payment` is present only when the `order_payment` config block is set (see `docs/config.md`). It holds only the configured fields; a configured field with an empty column is `null`.

#### Get Products of Order
- Endpoint: `/api/v1/order/{orderId}/products`
- Method: `GET`
- Description: Retrieves products belonging to the given order.
- Response:
  ```json
  {
    "data": [
      {
        "discount_amount": 0,
        "discount_type": "",
        "ean": "",
        "isbn": "",
        "jan": "",
        "location": "",
        "model": "SKU-001",
        "mpn": "",
        "name": "Sample Product A",
        "order_id": 10234,
        "price": 49.95,
        "product_id": 5970,
        "product_uid": "02bc1ea8-70d3-11ef-b7f7-00155d018000",
        "quantity": 1,
        "reward": 0,
        "sku": "SKU-001",
        "tax": 0,
        "total": 49.95,
        "upc": "",
        "weight": 0
      }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

#### Change Order Status
- Endpoint: `/api/v1/order`
- Method: `POST`
- Description: Sets a new status and optional comment for one or more orders. An order the customer has withdrawn from may keep its status, see `order_status` in [config.md](config.md); the response is still a success.
- Request Body:
  ```json
  {
    "data": [
      {
        "order_id": 10234,
        "order_status_id": 5,
        "comment": "Status updated by OCAPI"
      }
    ]
  }
  ```
- Response:
  ```json
  {
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

#### Get Orders by Status
- Endpoint: `/api/v1/orders/{orderStatusId}`
- Method: `GET`
- Query Parameters:
  - `from_date` (optional, RFC3339). If omitted, defaulted to 30 days ago.
- Description: Returns up to 100 IDs of orders that are in the given status and were modified since `from_date`, most recently modified first.
- Response:
  ```json
  {
    "data": [10234, 10235, 10250],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```
#### Get Payments by Time
- Endpoint: `/api/v1/payments`
- Method: `GET`
- Query Parameters:
  - `from_date` (required, RFC3339): return payments whose time is after this moment.
  - `after_id` (optional): order id of the last row of the previous page; rows with a time equal to `from_date` are returned only when their order id is greater. Default `0`.
  - `status` (optional): comma-separated payment statuses to return, e.g. `paid,canceled`. Ignored when no status column is configured.
  - `limit` (optional): page size, `1..500`, default `500`.
- Description: Lists payment data of orders ordered by payment time, then order id. Requires `order_payment.time_field`; otherwise answers `501`. Orders with an empty time are not listed. To read the next page, pass the `time` and `order_id` of the last row as `from_date` and `after_id`.
- Response:
  ```json
  {
    "data": [
      { "order_id": 10234, "status": "paid", "id": "pi_3Q...", "amount": 149.9, "time": "2025-03-02T10:15:00Z" },
      { "order_id": 10241, "status": "canceled", "id": "pi_3R...", "amount": 59.0, "time": "2025-03-02T11:40:12Z" }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

### Customers

#### Update Customer Group
- Endpoint: `/api/v1/customer`
- Method: `POST`
- Description: Sets `customer_group_id` for existing customers. Customers are addressed by their OpenCart `customer_id`; the endpoint never creates customers.
- Request Body:
  ```json
  {
    "data": [
      {
        "customer_id": 1042,
        "customer_group_id": 5
      }
    ]
  }
  ```
- Response:
  ```json
  {
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

#### List Customers
- Endpoint: `/api/v1/customers`
- Method: `GET`
- Query Parameters:
  - `limit` (optional, default 100, max 500)
  - `offset` (optional, default 0)
- Description: Returns a page of customers ordered by `customer_id`. Used to match customers migrated from a legacy site with the accounting system by phone or email.
- Response:
  ```json
  {
    "data": [
      {
        "customer_id": 1042,
        "customer_group_id": 3,
        "firstname": "Anna",
        "lastname": "Koval",
        "email": "anna@example.com",
        "telephone": "+380671234567",
        "status": 1
      }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2025-03-24T11:22:39Z"
  }
  ```

#### List Customer Duplicates
- Endpoint: `/api/v1/customer/duplicates`
- Method: `GET`
- Description: Returns telephones shared by more than one customer account. Telephones are compared by their last 9 digits (non-digits ignored), so `+380671234567`, `0671234567` and `(067) 123-45-67` are one telephone; telephones with fewer than 9 digits are skipped. `telephone` in the response is that 9-digit key. For each account: `orders` — number of placed orders (`order_status_id > 0`), `last_order` — date of the latest one in shop time (`YYYY-MM-DD HH:MM:SS`, empty if none). Already merged telephones stay in the list, with the duplicates at `status` 0.
- Response:
  ```json
  {
    "data": [
      {
        "telephone": "671234567",
        "customers": [
          {
            "customer_id": 1042,
            "customer_group_id": 3,
            "status": 1,
            "telephone": "+380671234567",
            "email": "anna@example.com",
            "firstname": "Anna",
            "lastname": "Koval",
            "orders": 4,
            "last_order": "2026-12-01 10:15:00"
          }
        ]
      }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-12-20T11:22:39Z"
  }
  ```

#### Merge Customer Accounts
- Endpoint: `/api/v1/customer/merge`
- Method: `POST`
- Description: For every telephone in `data` merges all accounts with this telephone (same 9-digit key as above) into the main account. The main account is `customer_id` when it is given and has this telephone; otherwise the account with the latest placed order, then an active account, then the latest login (`customer_ip`), then the highest `customer_id`. Rows of the other accounts in `order`, `address`, `customer_reward`, `customer_transaction`, `customer_wishlist`, `customer_history`, `return`, `coupon_history`, `review` and `customer_product_special` move to the main account; wishlist items and personal prices of products the main account already has (or got from a better ranked duplicate) are dropped instead; tables missing in the shop are skipped. If the main account has no valid default address, it gets the default address of the best ranked duplicate or its newest address. `customer_group_id` must exist in `customer_group`, otherwise the telephone gets an error and nothing changes. The main account gets `customer_group_id` and `status` 1 (also when it is the only account of the telephone), the duplicates `status` 0; nothing is deleted. Each telephone is one transaction; an error of one telephone is reported in its result and the rest of the batch is processed. Repeating a merge changes nothing.
- With `"dry_run": true` nothing is written: `moved` counts the rows that would move, and `kept` counts rows of the duplicates in other tables with a `customer_id` column that the merge leaves in place.
- Request Body:
  ```json
  {
    "data": [
      { "telephone": "+380671234567", "customer_id": 1042, "customer_group_id": 5 },
      { "telephone": "0501112233", "customer_group_id": 2 }
    ],
    "dry_run": false
  }
  ```
- Response (`moved` and `kept` are omitted when empty; `customer_id` is the main account):
  ```json
  {
    "data": [
      {
        "telephone": "671234567",
        "customer_id": 1042,
        "customer_group_id": 5,
        "disabled": [877, 1301],
        "moved": { "order": 3, "address": 2 }
      },
      {
        "telephone": "501112233",
        "disabled": [],
        "error": "no customer with this telephone"
      }
    ],
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-12-20T11:22:39Z"
  }
  ```

#### Sync Customer Personal Prices
- **Endpoint:** `/api/v1/customer/special/sync`
- **Method:** `POST`
- **Description:** Full replacement of personal prices (`customer_product_special`) for every `customer_id` in the request: all rows of the customer are deleted, then the rows from the request are inserted. Several non-overlapping intervals per customer × product are allowed. All rows of one customer must be in the same request. Unknown `product_uid` values and customers missing on the site are skipped and reported; the rest of the request is written.
- **Request Body:**
  ```json
  {
    "data": [
      {
        "customer_id": 1042,
        "product_uid": "28ac4a2c-6f4c-11ef-b7f7-00155d018000",
        "price": 70.00,
        "date_start": "2026-10-19T14:00:00",
        "date_end": "2026-10-19T18:00:01"
      }
    ]
  }
  ```
  Dates `date_start`/`date_end` are the shop's local wall-clock time `YYYY-MM-DDTHH:MM:SS` **without** timezone offset or `Z` (also accepted: `YYYY-MM-DD HH:MM:SS`, `YYYY-MM-DD`). They are stored as is, without timezone conversion; the site compares them with `NOW()` in the shop timezone. An empty value, `0000-00-00...` or the 1C empty date `0001-01-01T00:00:00` means "no bound" (stored as `NULL`). `date_end` is exclusive.
- **Response:**
  ```json
  {
    "data": {
      "written": 1,
      "deleted": 2,
      "skipped_products": ["0b5d1c7e-0000-0000-0000-000000000000"],
      "skipped_customers": [999999]
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-10-19T12:09:46Z"
  }
  ```

#### Delete Customer Personal Prices
- **Endpoint:** `/api/v1/customer/special/delete/clients`
- **Method:** `POST`
- **Description:** Deletes all personal prices of the listed customers.
- **Request Body:**
  ```json
  {
    "data": [1042, 1043]
  }
  ```
- **Response:**
  ```json
  {
    "data": {
      "written": 0,
      "deleted": 3,
      "skipped_products": [],
      "skipped_customers": []
    },
    "success": true,
    "status_message": "Success",
    "timestamp": "2026-10-19T12:09:46Z"
  }
  ```
