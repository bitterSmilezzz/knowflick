/**
 * 从笔记正文里取出可识别的图片引用（P1-1 笔记内图片）。
 *
 * 只有以 media/image/ 开头的库内路径才算：外链图片不在库里，识别不了；
 * 同一张图被引用多次只算一次（识别是按「附件路径 + 页」存的，重复会撞主键）。
 */
const NOTE_IMAGE_REF = /!\[[^\]]*\]\((media\/image\/[A-Za-z0-9._-]+)\)/g;

export function noteImagePaths(bodyMd: string): string[] {
  const paths = new Set<string>();
  for (const match of bodyMd.matchAll(NOTE_IMAGE_REF)) paths.add(match[1]);
  return [...paths];
}
