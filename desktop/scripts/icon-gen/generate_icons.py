#!/usr/bin/env python3
"""
图标生成脚本
用法: python generate_icons.py --input source.png --output_dir ./output
可选: --remove_watermark 启用水印修复（需指定水印区域）
      --watermark_rect x1,y1,x2,y2  水印矩形坐标（左上和右下）
      --crop_watermark               直接裁剪水印区域（若水印在边缘）
"""

import os
import argparse
from PIL import Image
import numpy as np
import cv2  # 用于 inpaint


def remove_watermark_inpaint(image_path, rect, output_path=None):
    """使用 OpenCV 修复水印区域（inpaint）"""
    img = cv2.imread(image_path)
    if img is None:
        raise FileNotFoundError(f"无法读取图片: {image_path}")
    x1, y1, x2, y2 = rect
    # 创建掩码，水印区域为白色
    mask = np.zeros(img.shape[:2], dtype=np.uint8)
    mask[y1:y2, x1:x2] = 255
    # 使用 Telea 算法修复
    result = cv2.inpaint(img, mask, inpaintRadius=3, flags=cv2.INPAINT_TELEA)
    if output_path:
        cv2.imwrite(output_path, result)
    return result


def crop_watermark(image_path, rect, output_path=None):
    """直接裁剪掉水印区域（保留剩余部分）"""
    img = Image.open(image_path)
    x1, y1, x2, y2 = rect
    # 裁剪：取水印之外的区域（假设水印在角落，保留最大矩形）
    # 更简单：直接裁剪掉包含水印的边缘
    # 这里根据需求可自定义，此处示例：若水印在右下角，则裁剪掉右下角
    # 实际应保留主体，所以我们取水印之外的最大矩形，例如：
    # 从左上到水印左上，或从水印右下到右下，需判断水印位置
    # 为简化，我们只提供一种通用方式：用户可自行用图像编辑器处理。
    # 此处仅作演示，不实现复杂裁剪。
    raise NotImplementedError("裁剪水印功能需根据实际布局实现，建议手动处理或使用 inpaint。")


def resize_and_save(image, size, output_path, format='PNG'):
    """缩放并保存图片"""
    # 使用高质量缩放（LANCZOS）
    resized = image.resize(size, Image.Resampling.LANCZOS)
    if format.upper() == 'PNG':
        resized.save(output_path, 'PNG')
    elif format.upper() == 'ICO':
        # 保存为 ICO，需要确保尺寸符合要求
        resized.save(output_path, format='ICO', sizes=[size])
    else:
        resized.save(output_path)


def generate_icons(source_path, output_dir, watermark_rect=None, use_inpaint=True, crop=False):
    """主生成函数"""
    os.makedirs(output_dir, exist_ok=True)

    # 处理水印
    if watermark_rect:
        if use_inpaint:
            print("使用 inpaint 修复水印...")
            # 修复后保存临时文件
            temp_path = os.path.join(output_dir, '_temp_no_watermark.png')
            remove_watermark_inpaint(source_path, watermark_rect, temp_path)
            source_img = Image.open(temp_path)
        elif crop:
            print("尝试裁剪水印...")
            crop_watermark(source_path, watermark_rect)  # 未实现
            return
    else:
        source_img = Image.open(source_path)

    # 确保图片为 RGBA 模式（支持透明度），如果没有则转换
    if source_img.mode != 'RGBA':
        source_img = source_img.convert('RGBA')

    # 1. 窗口图标：512x512 PNG
    icon_512 = source_img.resize((512, 512), Image.Resampling.LANCZOS)
    icon_512.save(os.path.join(output_dir, 'icon.png'), 'PNG')
    print("生成 icon.png (512x512)")

    # 2. 系统托盘：16x16 和 32x32 PNG
    tray_16 = source_img.resize((16, 16), Image.Resampling.LANCZOS)
    tray_32 = source_img.resize((32, 32), Image.Resampling.LANCZOS)
    tray_16.save(os.path.join(output_dir, 'tray-16.png'), 'PNG')
    tray_32.save(os.path.join(output_dir, 'tray-32.png'), 'PNG')
    print("生成 tray-16.png 和 tray-32.png")

    # 3. favicon：建议使用 SVG，但无法从位图生成；生成 PNG 并提示
    favicon_png = source_img.resize((64, 64), Image.Resampling.LANCZOS)
    favicon_png.save(os.path.join(output_dir, 'favicon.png'), 'PNG')
    print("生成 favicon.png (64x64)，请使用矢量工具（如 Inkscape）手动转换为 favicon.svg")
    print("或使用在线工具将 PNG 转为 SVG。")

    # 4. 安装包/EXE 图标：多尺寸 ICO
    # 准备多种尺寸
    sizes = [(16, 16), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
    ico_images = []
    for size in sizes:
        resized = source_img.resize(size, Image.Resampling.LANCZOS)
        ico_images.append(resized)
    # 保存为 ICO（Pillow 支持多尺寸 ICO）
    ico_path = os.path.join(output_dir, 'icon.ico')
    # 注意：Pillow 保存 ICO 时，需将所有尺寸放入一个列表
    ico_images[0].save(ico_path, format='ICO', sizes=[(w, h) for w, h in sizes], append_images=ico_images[1:])
    print(f"生成 icon.ico (包含尺寸: {sizes})")

    # 清理临时文件
    if watermark_rect and use_inpaint:
        os.remove(os.path.join(output_dir, '_temp_no_watermark.png'))


def main():
    parser = argparse.ArgumentParser(description="生成应用所需的多种图标，并可选去除水印")
    parser.add_argument('--input', required=True, help='源图片路径（带水印）')
    parser.add_argument('--output_dir', default='./output', help='输出目录')
    parser.add_argument('--remove_watermark', action='store_true', help='启用水印修复（需指定 --watermark_rect）')
    parser.add_argument('--watermark_rect', type=str, help='水印矩形: x1,y1,x2,y2（例如 "10,10,100,40"）')
    parser.add_argument('--crop_watermark', action='store_true', help='直接裁剪水印区域（仅当水印在边缘时有效）')
    args = parser.parse_args()

    watermark_rect = None
    if args.watermark_rect:
        coords = list(map(int, args.watermark_rect.split(',')))
        if len(coords) != 4:
            raise ValueError("watermark_rect 必须为 x1,y1,x2,y2 格式")
        watermark_rect = tuple(coords)

    generate_icons(
        source_path=args.input,
        output_dir=args.output_dir,
        watermark_rect=watermark_rect,
        use_inpaint=args.remove_watermark,
        crop=args.crop_watermark
    )


if __name__ == '__main__':
    main()