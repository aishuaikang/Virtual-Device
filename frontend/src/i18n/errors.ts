export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function errorReason(error: unknown): string | undefined {
  const message = errorText(error);
  if (/FPV 视频预设无效/.test(message)) return "fpv.invalidPreset";
  if (/FPV 视频文件无法读取/.test(message)) return "fpv.unreadable";
  if (/FPV 视频需要 FFmpeg/.test(message)) return "fpv.needsFFmpeg";
  if (/FPV 视频格式不支持/.test(message)) return "fpv.unsupported";
  if (/FPV RTSP 端口/.test(message)) return "fpv.badPort";
  const rtsp = /FPV RTSP 监听/.test(message);
  if (/GPS 本机 IP/.test(message)) return "gps.badSource";
  if (/GPS 站点坐标|GPS 海拔/.test(message)) return "gps.badPosition";
  if (/GPS 平台地址|GPS 端口/.test(message)) return "gps.badServer";
  if (/场景名不能包含/.test(message)) return "scene.invalidName";
  if (/场景 .+ 已存在/.test(message)) return "scene.duplicate";
  if (/监听地址重复/.test(message)) return "workspace.portConflict";
  if (/设备ID(必须|不能重复)/.test(message)) return "workspace.invalidID";
  if (/最小推送速度不能/.test(message)) return "workspace.rangeError";
  if (/address already in use|only one usage|端口.*占用/i.test(message)) return rtsp ? "fpv.inUse" : "errors.addressInUse";
  if (/permission denied|access is denied|权限不足/i.test(message)) return rtsp ? "fpv.permission" : "errors.permission";
  if (rtsp) return "fpv.listen";
  if (/timeout|timed out|deadline exceeded|超时/i.test(message)) return "errors.timeout";
  if (/connection refused|network is unreachable|no route to host|连接.*失败/i.test(message)) return "errors.connection";
  if (/运行中|请先停止模拟器/.test(message)) return "errors.runningConfig";
  if (/配置.*(错误|无效|失败)|必须|不能为|不能为空|invalid config/i.test(message)) return "errors.invalidConfig";
  return undefined;
}
