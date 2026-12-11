export const diagnostics = {
  panelTitle: '结构诊断',
  empty: '暂无结构告警',
  allIgnoredEmpty: '当前告警已全部忽略',
  ignoreCategory: '忽略此类',
  restoreIgnored: '恢复已忽略 ({count})',
  attachAllSuspicious: '全部并入上一章',
  expandMore: '展开其余 {count} 处',
  collapseItems: '收起',
  chapterPosition: '#{index}',
  lineTag: '第 {line} 行',
  itemCount: '{count} 处',
  bookScopeTag: '整书',
  candidatesLabel: '章内疑似标题',
  actions: {
    splitHere: '拆章',
    attachPrevious: '并入上一章',
    deleteChapter: '删除章节',
    deleteChaptersCount: '删除这 {count} 项',
    switchRule: '改用 {rule}',
    openRecognition: '调整识别规则',
  },
  codes: {
    textioLowConfidence: {
      title: '编码置信度较低',
      detail: '识别为 {charset}（置信度 {confidence}），请核对正文或手动切换编码。',
    },
    textioMaybeWrongCharset: {
      title: '疑似编码误判',
      detail: '发现 {lines} 行疑似乱码，建议切换编码重新读取。',
    },
    cleanMojibakeLine: {
      title: '疑似乱码行',
      detail: '乱码评分 {score}，仅标记提示，不自动改写。',
    },
    outlineNoHeading: {
      title: '未识别到章节标题',
      detail: '已按全文单节点处理，可在「识别」中切换或自定义规则。',
    },
    outlineLowStructureScore: {
      title: '结构得分偏低',
      detail: '当前规则「{rule}」综合分仅 {score}，建议核对目录或切换规则。',
    },
    outlineSparseHeadings: {
      title: '章节识别过稀',
      detail:
        '全书仅识别出 {chapters} 章（均长约 {avgRunes} 字，大章占比 {largeRatio}），可能漏切大量章节。',
    },
    outlineDenseHeadings: {
      title: '章节识别过密',
      detail:
        '共切出 {chapters} 章（中位仅 {medianRunes} 字，短章占比 {shortRatio}），可能误切了正文行。',
    },
    outlineOversizedFrontMatter: {
      title: '前言正文过大',
      detail: '前言共 {runes} 字，可能漏识别开篇章节标题。',
    },
    outlineTocCluster: {
      title: '疑似嵌入目录页',
      detail: '自「{firstTitle}」至「{lastTitle}」连续 {count} 个空短章，疑似原书目录列表。',
    },
    outlineOrdinalGap: {
      title: '章节序号跳号',
      detail: '「{after}」与「{before}」之间疑似缺少第 {missing} 章。',
    },
    outlineOrdinalReorder: {
      title: '章节序号乱序',
      detail: '序号从 {from} 异常跳至 {to}，请确认是否乱序或误判。',
    },
    outlineDuplicateOrdinal: {
      title: '章节序号重复',
      detail: '「{title}」与上一章「{prevTitle}」同为第 {ordinal} 章，请确认是否标重或重复拼接。',
    },
    outlineOrdinalReset: {
      title: '序号重新归 1',
      detail: '「{title}」前未出现卷/部标题，序号由 {from} 重新从 1 开始，可能漏识别卷标题。',
    },
    outlineDuplicateTitle: {
      title: '重复章节标题',
      detail: '「{title}」与前文标题重复，请确认是否重复粘贴或分节。',
    },
    outlineLevelJump: {
      title: '层级跳变',
      detail: '节点层级由 {from} 跳至 {to}，请核对卷/章归属。',
    },
    outlineOversized: {
      title: '超大章节',
      detail: '正文共 {runes} 字，远高于常规章长，可能漏识别中间标题。',
      detailWithRatio: '正文共 {runes} 字（约为中位数 {ratio} 倍），可能漏识别中间标题。',
    },
    outlineTinyChapter: {
      title: '极短章节',
      detail: '正文仅 {runes} 字，可能是目录页、空章或误判标题。',
    },
    outlineSuspiciousTitle: {
      title: '疑似误判标题',
      detail: '「{title}」具有正文或离群特征，可按需「并入上一章」。',
    },
    outlineAuthorNote: {
      title: '疑似作者感言',
      detail: '「{title}」疑似非正文，可按需删除或并入邻近章节。',
    },
    outlineRecovered: {
      title: '跳号回补章节',
      detail: '在缺号区间找回候选章节（序号 {ordinal}），请复核。',
    },
  },
}
