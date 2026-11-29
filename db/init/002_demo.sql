-- Decode the UTF-8 literals below regardless of the MySQL client locale.
SET NAMES utf8mb4;

START TRANSACTION;

SET @cover = 'https://placehold.co/1000x600/png?text=MotoShowroom';

INSERT INTO bike (name, series, price, params, cover, status, sort)
VALUES ('Trail 500', 'Adventure', 3680000, JSON_OBJECT('排量', '471 cc', '整备质量', '198 kg'), @cover, 'published', 10);
SET @trail = LAST_INSERT_ID();

INSERT INTO bike (name, series, price, params, cover, status, sort)
VALUES ('City 300', 'Street', 1980000, JSON_OBJECT('排量', '292 cc', '整备质量', '153 kg'), @cover, 'published', 20);
SET @city = LAST_INSERT_ID();

INSERT INTO bike (name, series, price, params, cover, status, sort)
VALUES ('Road 650', 'Touring', 4980000, JSON_OBJECT('排量', '649 cc'), @cover, 'draft', 30);

INSERT INTO bike_image (bike_id, url, type, sort)
VALUES (@trail, @cover, 'cover', 0),
       (@trail, 'https://placehold.co/1000x600/png?text=Trail+500+Detail', 'detail', 10),
       (@city, @cover, 'cover', 0);

INSERT INTO banner (title, image, bike_id, status, sort)
VALUES ('探索 Trail 500', @cover, @trail, 'published', 10),
       ('城市通勤车型', @cover, @city, 'published', 20),
       ('MotoShowroom', @cover, NULL, 'published', 30);

INSERT INTO news (title, image, summary, bike_id, status, sort)
VALUES ('Trail 500 车型介绍', @cover, '查看探险车型参数和图集。', @trail, 'published', 10);

COMMIT;
