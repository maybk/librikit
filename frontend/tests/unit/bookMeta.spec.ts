import { describe, expect, it } from 'vite-plus/test'
import { parsePreviewBookFilename } from '@/api/preview/fixtures/bookMeta'

describe('parsePreviewBookFilename (parity with Go storage.ParseBookFilename)', () => {
  const cases: ReadonlyArray<readonly [string, string, string]> = [
    ['星港图书管理员 作者：林晚舟.txt', '星港图书管理员', '林晚舟'],
    ['/Users/demo/Books/《山海长歌》作者：观海客（精校版全本）.txt', '山海长歌', '观海客'],
    ['【完结】西游记（吴承恩）.txt', '西游记', '吴承恩'],
    ['雾都夜行录-青川_精校版.txt', '雾都夜行录', '青川'],
    ['长夜星图#沈墨.md', '长夜星图', '沈墨'],
    ['Pride and Prejudice by Jane Austen.txt', 'Pride and Prejudice', 'Jane Austen'],
    ['《北境风雪录》陆行舟 著（无删减）.txt', '北境风雪录', '陆行舟'],
    ['水浒传_作者_施耐庵.txt', '水浒传', '施耐庵'],
    ['C:\\Users\\demo\\Books\\红楼梦-曹雪芹.txt', '红楼梦', '曹雪芹'],
    ['  书名\x00\n副题  作者：测试\t者.txt', '书名 副题', '测试 者'],
    ['2024-05-01-notes.md', '2024-05-01-notes', ''],
    ['精校版.txt', '精校版', ''],
  ]

  it.each(cases)('parses %s -> (%s, %s)', (input, wantTitle, wantAuthor) => {
    expect(parsePreviewBookFilename(input)).toEqual({
      name: wantTitle,
      author: wantAuthor,
      genre: '',
    })
  })
})
