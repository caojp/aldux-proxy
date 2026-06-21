import React, { useState, useRef, useEffect, useCallback } from 'react';
import { captchaAPI } from '@/api/client';
import type { SliderCaptcha as SliderCaptchaType } from '@/types';

interface SliderCaptchaProps {
  onSuccess: (captchaId: string, sliderX: number, token: string) => void;
  onFail?: () => void;
  onRefresh?: () => void;
}

export default function SliderCaptcha({ onSuccess, onFail, onRefresh }: SliderCaptchaProps) {
  const [captcha, setCaptcha] = useState<SliderCaptchaType | null>(null);
  const [loading, setLoading] = useState(true);
  const [isDragging, setIsDragging] = useState(false);
  const [sliderLeft, setSliderLeft] = useState(0);
  const [isVerified, setIsVerified] = useState(false);
  const [verifyStatus, setVerifyStatus] = useState<'idle' | 'success' | 'fail'>('idle');
  
  const containerRef = useRef<HTMLDivElement>(null);
  const sliderRef = useRef<HTMLDivElement>(null);
  const startXRef = useRef(0);
  const startLeftRef = useRef(0);

  const containerWidth = 320;
  const sliderWidth = 50;  // 拼图块宽度
  const sliderButtonWidth = 50;  // 滑块按钮宽度
  const maxLeft = containerWidth - sliderButtonWidth;

  const loadCaptcha = useCallback(async () => {
    setLoading(true);
    setIsVerified(false);
    setVerifyStatus('idle');
    setSliderLeft(0);
    
    try {
      const res = await captchaAPI.getSlider();
      if (res.success && res.data) {
        setCaptcha(res.data);
      }
    } catch (error) {
      console.error('Failed to load captcha:', error);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCaptcha();
  }, [loadCaptcha]);

  const handleMouseDown = (e: React.MouseEvent) => {
    if (isVerified || loading) return;
    
    e.preventDefault();
    setIsDragging(true);
    startXRef.current = e.clientX;
    startLeftRef.current = sliderLeft;
  };

  const handleMouseMove = useCallback((e: MouseEvent) => {
    if (!isDragging || isVerified) return;

    const deltaX = e.clientX - startXRef.current;
    let newLeft = startLeftRef.current + deltaX;
    
    newLeft = Math.max(0, Math.min(newLeft, maxLeft));
    setSliderLeft(newLeft);
  }, [isDragging, isVerified, maxLeft]);

  const handleMouseUp = useCallback(async () => {
    if (!isDragging || isVerified || !captcha) return;

    setIsDragging(false);

    if (sliderLeft < 10) {
      setSliderLeft(0);
      return;
    }

    try {
      // 将滑块按钮的位置转换为背景图中拼图块的位置
      // 滑块按钮中心 = sliderLeft + sliderButtonWidth/2
      // 拼图块中心 = 拼图块 X + sliderWidth/2
      // 对齐时: sliderLeft + sliderButtonWidth/2 = 拼图块 X + sliderWidth/2
      // 拼图块 X = sliderLeft + (sliderButtonWidth - sliderWidth) / 2
      const offset = (sliderButtonWidth - sliderWidth) / 2;
      const actualSliderX = Math.round(sliderLeft + offset);

      const res = await captchaAPI.verifySlider({
        captcha_id: captcha.captcha_id,
        slider_x: actualSliderX,
      });

      if (res.success) {
        setIsVerified(true);
        setVerifyStatus('success');
        // 传递验证token给父组件
        const token = res.data?.token || res.data?.verified_token || '';
        onSuccess(captcha.captcha_id, actualSliderX, token);
      } else {
        setVerifyStatus('fail');
        onFail?.();
        setTimeout(() => {
          loadCaptcha();
          onRefresh?.();
        }, 1000);
      }
    } catch (error) {
      setVerifyStatus('fail');
      onFail?.();
      setTimeout(() => {
        loadCaptcha();
        onRefresh?.();
      }, 1000);
    }
  }, [isDragging, isVerified, captcha, sliderLeft, loadCaptcha, onSuccess, onFail, onRefresh]);

  useEffect(() => {
    if (isDragging) {
      document.addEventListener('mousemove', handleMouseMove);
      document.addEventListener('mouseup', handleMouseUp);
    }
    return () => {
      document.removeEventListener('mousemove', handleMouseMove);
      document.removeEventListener('mouseup', handleMouseUp);
    };
  }, [isDragging, handleMouseMove, handleMouseUp]);

  const handleRefresh = (e: React.MouseEvent) => {
    e.preventDefault();
    loadCaptcha();
    onRefresh?.();
  };

  if (loading) {
    return (
      <div className="captcha-container" style={{ width: containerWidth, height: 220, display: 'flex', alignItems: 'center', justifyContent: 'center', background: '#f5f5f5', borderRadius: 8 }}>
        <span style={{ color: '#999' }}>加载中...</span>
      </div>
    );
  }

  return (
    <div className="captcha-container" style={{ width: containerWidth }}>
      <div 
        className="captcha-image"
        style={{
          position: 'relative',
          width: containerWidth,
          height: 160,
          borderRadius: 8,
          overflow: 'hidden',
          marginBottom: 16,
          background: '#f5f5f5',
        }}
      >
        {captcha && (
          <>
            <img 
              src={captcha.background} 
              alt="captcha background"
              style={{ width: '100%', height: '100%', display: 'block' }}
            />
            <div
              style={{
                position: 'absolute',
                left: sliderLeft,
                top: captcha.slider_y,
                width: sliderWidth,
                height: sliderWidth,
                transition: isDragging ? 'none' : 'left 0.3s ease',
                pointerEvents: 'none',
              }}
            >
              <img 
                src={captcha.slider} 
                alt="slider"
                style={{ width: '100%', height: '100%', display: 'block' }}
              />
            </div>
          </>
        )}
        
        <button
          onClick={handleRefresh}
          style={{
            position: 'absolute',
            top: 8,
            right: 8,
            width: 28,
            height: 28,
            borderRadius: '50%',
            background: 'rgba(255, 255, 255, 0.9)',
            border: 'none',
            cursor: 'pointer',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            fontSize: 16,
          }}
          title="刷新验证码"
        >
          🔄
        </button>

        {verifyStatus === 'success' && (
          <div style={{
            position: 'absolute',
            inset: 0,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            background: 'rgba(0, 0, 0, 0.5)',
          }}>
            <span style={{ color: '#52c41a', fontSize: 18, fontWeight: 'bold' }}>✓ 验证成功</span>
          </div>
        )}
        {verifyStatus === 'fail' && (
          <div style={{
            position: 'absolute',
            inset: 0,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            background: 'rgba(0, 0, 0, 0.5)',
          }}>
            <span style={{ color: '#ff4d4f', fontSize: 18, fontWeight: 'bold' }}>✗ 验证失败</span>
          </div>
        )}
      </div>

      <div
        className="slider-track"
        style={{
          position: 'relative',
          width: containerWidth,
          height: 44,
          background: '#f5f5f5',
          borderRadius: 22,
          border: '1px solid #e8e8e8',
          overflow: 'hidden',
        }}
      >
        <div
          className="slider-progress"
          style={{
            position: 'absolute',
            left: 0,
            top: 0,
            height: '100%',
            width: sliderLeft + sliderWidth / 2,
            background: isVerified ? '#52c41a' : '#1890ff',
            transition: isDragging ? 'none' : 'all 0.3s ease',
            borderRadius: 22,
          }}
        />
        
        <div
          className="slider-text"
          style={{
            position: 'absolute',
            inset: 0,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            color: isVerified ? '#fff' : '#999',
            fontSize: 14,
            userSelect: 'none',
            pointerEvents: 'none',
          }}
        >
          {isVerified ? '验证成功' : '向右滑动完成验证'}
        </div>

        <div
          ref={sliderRef}
          className="slider-button"
          onMouseDown={handleMouseDown}
          style={{
            position: 'absolute',
            left: sliderLeft,
            top: 2,
            width: 40,
            height: 38,
            background: isVerified ? '#52c41a' : '#fff',
            border: `2px solid ${isVerified ? '#52c41a' : '#1890ff'}`,
            borderRadius: 19,
            cursor: isVerified ? 'default' : 'grab',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            transition: isDragging ? 'none' : 'left 0.3s ease',
            boxShadow: '0 2px 8px rgba(0, 0, 0, 0.15)',
          }}
        >
          <span style={{ fontSize: 18, color: isVerified ? '#fff' : '#1890ff' }}>
            {isVerified ? '✓' : '→'}
          </span>
        </div>
      </div>
    </div>
  );
}
