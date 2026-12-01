/** 审计操作与结果的中文标签（界面用，不含业务正文）。 */
export function auditOperationLabel(operation: string): string {
  switch (operation) {
    case "card_write": return "创建知识卡";
    case "material_write": return "添加素材";
    case "library_read": return "读取全库";
    default: return operation;
  }
}
export function auditOutcomeLabel(outcome: string): string {
  return outcome === "allowed" ? "允许" : outcome === "denied" ? "拒绝" : outcome;
}
export function auditClientLabel(label: string): string {
  return label.trim() ? label : "已删除连接";
}