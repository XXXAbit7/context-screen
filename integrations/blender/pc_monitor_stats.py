"""Read-only scene statistics exporter for PC Context Monitor (Blender 3.x / 4.x / 5.x)."""
import datetime as _dt
import json
from pathlib import Path

import bpy

OUT_FILE = Path.home() / ".pc-monitor" / "blender_stats.json"


def _export_stats():
    try:
        OUT_FILE.parent.mkdir(parents=True, exist_ok=True)
        deps = bpy.context.evaluated_depsgraph_get()
        verts = 0
        faces = 0
        tris = 0
        objs = 0
        for obj in bpy.context.scene.objects:
            if obj.type == "MESH":
                objs += 1
                eval_obj = obj.evaluated_get(deps)
                mesh = eval_obj.to_mesh()
                if mesh:
                    verts += len(mesh.vertices)
                    faces += len(mesh.polygons)
                    mesh.calc_loop_triangles()
                    tris += len(mesh.loop_triangles)
                eval_obj.to_mesh_clear()
        fp = bpy.data.filepath
        payload = {
            "file": Path(fp).name if fp else "未保存工程",
            "faces": faces,
            "verts": verts,
            "tris": tris,
            "objects": objs,
            "updated": _dt.datetime.now().strftime("%H:%M:%S"),
        }
        OUT_FILE.write_text(json.dumps(payload, ensure_ascii=False), encoding="utf-8")
    except Exception:
        pass
    return 2.0


def register():
    if not bpy.app.timers.is_registered(_export_stats):
        bpy.app.timers.register(_export_stats, first_interval=1.0, persistent=True)


if __name__ == "__main__":
    register()
